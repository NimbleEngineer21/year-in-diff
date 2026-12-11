package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const linearURL = "https://api.linear.app/graphql"
const notionURL = "https://api.notion.com/v1"
const notionVersion = "2025-09-03"
const linearViewer = "query { viewer { id } }"

var atlasHost = regexp.MustCompile(`^[a-z0-9-]+\.atlassian\.net$`)
var atlasUUID = regexp.MustCompile(`^[a-fA-F0-9-]{36}$`)

type providerConfig struct{ site, email, cloudID, userID string }

func atlasOrigin(c providerConfig, provider string) (string, error) {
	if c.cloudID != "" {
		if !atlasUUID.MatchString(c.cloudID) {
			return "", errors.New("the Atlassian cloud ID must be a UUID")
		}
		return "https://api.atlassian.com/ex/" + provider + "/" + c.cloudID, nil
	}
	u, err := url.Parse(c.site)
	if err != nil || u.Scheme != "https" || u.User != nil || !atlasHost.MatchString(u.Host) || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("use an HTTPS *.atlassian.net site URL or an Atlassian cloud ID")
	}
	switch u.Path {
	case "", "/", "/wiki", "/wiki/":
	default:
		return "", errors.New("invalid Atlassian site path")
	}
	return "https://" + u.Host, nil
}

func identify(a *api, provider string, c providerConfig, tries int) (object, error) {
	switch provider {
	case "github", "github-issues":
		r, e := a.graphql(ghURL, ghViewer, nil, tries)
		return asObject(r["viewer"]), e
	case "linear":
		r, e := a.graphql(linearURL, linearViewer, nil, tries)
		return asObject(r["viewer"]), e
	case "jira", "confluence":
		origin, err := atlasOrigin(c, provider)
		if err != nil {
			return nil, err
		}
		path := "/rest/api/3/myself"
		if provider == "confluence" {
			path = "/wiki/rest/api/user/current"
		}
		return a.call(origin+path, nil, nil, tries)
	case "notion":
		return a.call(notionURL+"/users/me", nil, nil, tries)
	}
	return nil, errors.New("unsupported provider")
}

func jiraRow(n object, identity string) row {
	f := asObject(n["fields"])
	return row{Kind: "ticket", Source: "jira", ID: str(n, "id"), Actor: identity, Group: str(f, "project", "key"),
		Label: str(f, "summary"), At: instant(f, "created"), Done: instant(f, "resolutiondate"), Revision: instant(f, "updated")}
}

func jiraFetch(a *api, c providerConfig, start, end string) (result, error) {
	site, err := atlasOrigin(c, "jira")
	if err != nil {
		return result{}, err
	}
	viewer, err := identify(a, "jira", c, 2)
	if err != nil {
		return result{}, err
	}
	identity := str(viewer, "accountId")
	if identity == "" {
		return result{}, errors.New("Jira did not identify the viewer")
	}
	query := fmt.Sprintf(`(assignee = currentUser() OR reporter = currentUser()) AND ((created >= "%s" AND created < "%s") OR (resolved >= "%s" AND resolved < "%s")) ORDER BY created ASC`, start, end, start, end)
	req := object{"jql": query, "maxResults": 100, "fields": []string{"summary", "created", "resolutiondate", "updated", "project"}}
	out := result{Identity: identity}
	seen := map[string]bool{}
	for {
		res, err := a.call(site+"/rest/api/3/search/jql", nil, req, 2)
		if err != nil {
			return result{}, err
		}
		for _, n := range objects(res["issues"]) {
			out.Rows = append(out.Rows, jiraRow(n, identity))
		}
		next := str(res, "nextPageToken")
		if next == "" || asBool(res["isLast"]) {
			return out, nil
		}
		if err = forward(next, seen); err != nil {
			return result{}, err
		}
		req["nextPageToken"] = next
	}
}

func linearRow(n object, identity string) row {
	return row{Kind: "ticket", Source: "linear", ID: str(n, "id"), Actor: identity, Group: str(n, "team", "key"),
		Label: str(n, "title"), At: instant(n, "createdAt"), Done: instant(n, "completedAt"), Revision: instant(n, "updatedAt")}
}

func linearFetch(a *api, start, end string) (result, error) {
	viewer, err := identify(a, "linear", providerConfig{}, 2)
	if err != nil {
		return result{}, err
	}
	id := str(viewer, "id")
	if id == "" {
		return result{}, errors.New("Linear did not identify the viewer")
	}
	user, _ := json.Marshal(id)
	filters := fmt.Sprintf(`{and:[{or:[{assignee:{id:{eq:%s}}},{creator:{id:{eq:%s}}}]},{or:[{createdAt:{gte:%q,lt:%q}},{completedAt:{gte:%q,lt:%q}}]}]}`, user, user, start, end, start, end)
	query := "query($c:String) { issues(first:50,after:$c,includeArchived:true,filter:" + filters + ") {nodes { id title createdAt updatedAt completedAt team { key } } " + pageInfo + "}}"
	out := result{Identity: id}
	seen := map[string]bool{}
	var cursor any
	for {
		data, err := a.graphql(linearURL, query, object{"c": cursor}, 2)
		if err != nil {
			return result{}, err
		}
		res := asObject(data["issues"])
		for _, n := range objects(res["nodes"]) {
			out.Rows = append(out.Rows, linearRow(n, id))
		}
		if !asBool(field(res, "pageInfo", "hasNextPage")) {
			return out, nil
		}
		next := str(res, "pageInfo", "endCursor")
		if err = forward(next, seen); err != nil {
			return result{}, err
		}
		cursor = next
	}
}

func ownPageTime(identity, author, editor string, created, edited, reportingStart time.Time) time.Time {
	if editor == identity && !edited.IsZero() && (author != identity || created.IsZero() || created.Before(reportingStart) && !edited.Before(reportingStart)) {
		return edited
	}
	if author == identity {
		return created
	}
	return time.Time{}
}

func confluenceRow(n object, identity string, start time.Time) row {
	p := asObject(n["content"])
	history, version := asObject(p["history"]), asObject(p["version"])
	author := str(history, "createdBy", "accountId")
	edited := instant(version, "when")
	at := ownPageTime(identity, author, str(version, "by", "accountId"), instant(history, "createdDate"), edited, start)
	return row{Kind: "page", Source: "confluence", ID: str(p, "id"), Actor: identity, At: at, Group: str(p, "space", "key"), Label: str(p, "title"), Revision: edited}
}

func confluenceFetch(a *api, c providerConfig, start, end string, reportingStart time.Time) (result, error) {
	site, err := atlasOrigin(c, "confluence")
	if err != nil {
		return result{}, err
	}
	viewer, err := identify(a, "confluence", c, 2)
	if err != nil {
		return result{}, err
	}
	id := str(viewer, "accountId")
	if id == "" {
		return result{}, errors.New("Confluence did not identify the viewer")
	}
	cql := fmt.Sprintf(`type = page AND (creator = currentUser() OR contributor = currentUser()) AND ((created >= "%s" AND created < "%s") OR (lastModified >= "%s" AND lastModified < "%s"))`, start, end, start, end)
	params := url.Values{"cql": {cql}, "limit": {"50"}, "expand": {"content.history,content.version,content.space"}}
	out := result{Identity: id}
	seen := map[string]bool{}
	for {
		res, err := a.call(site+"/wiki/rest/api/search", params, nil, 2)
		if err != nil {
			return result{}, err
		}
		for _, n := range objects(res["results"]) {
			r := confluenceRow(n, id, reportingStart)
			if !r.At.IsZero() {
				out.Rows = append(out.Rows, r)
			}
		}
		next := str(res, "_links", "next")
		if next == "" {
			return out, nil
		}
		if err = forward(next, seen); err != nil {
			return result{}, err
		}
		parsed, err := url.Parse(next)
		if err != nil {
			return result{}, errors.New("invalid Confluence pagination link")
		}
		// Keep the verified endpoint; only carry pagination query parameters.
		for key, values := range parsed.Query() {
			params[key] = values
		}
	}
}

func notionRow(p object, identity string, start time.Time) row {
	if asBool(p["archived"]) || asBool(p["in_trash"]) {
		return row{}
	}
	created, edited := instant(p, "created_time"), instant(p, "last_edited_time")
	at := ownPageTime(identity, str(p, "created_by", "id"), str(p, "last_edited_by", "id"), created, edited, start)
	parent := asObject(p["parent"])
	group := str(parent, str(parent, "type"))
	if group == "" {
		group = "workspace"
	}
	return row{Kind: "page", Source: "notion", ID: str(p, "id"), Actor: identity, At: at, Group: group, Revision: edited}
}

func normalizeNotionID(s string) string { return strings.ReplaceAll(strings.ToLower(s), "-", "") }

func notionFetch(a *api, c providerConfig, start time.Time) (result, error) {
	viewer, err := identify(a, "notion", c, 2)
	if err != nil {
		return result{}, err
	}
	id := str(viewer, "bot", "owner", "user", "id")
	if str(viewer, "type") == "person" {
		id = str(viewer, "id")
	}
	if id != "" && c.userID != "" && normalizeNotionID(id) != normalizeNotionID(c.userID) {
		return result{}, errors.New("the configured Notion user differs from the token owner's identity")
	}
	if id == "" {
		id = c.userID
	}
	id = normalizeNotionID(id)
	if id == "" {
		return result{}, errors.New("set YID_NOTION_USER_ID to your own Notion user ID for a workspace connection")
	}
	req := object{"filter": object{"property": "object", "value": "page"}, "page_size": 100}
	seen := map[string]bool{}
	out := result{Identity: id}
	for {
		res, err := a.call(notionURL+"/search", nil, req, 2)
		if err != nil {
			return result{}, err
		}
		for _, n := range objects(res["results"]) {
			n["created_by"] = object{"id": normalizeNotionID(str(n, "created_by", "id"))}
			n["last_edited_by"] = object{"id": normalizeNotionID(str(n, "last_edited_by", "id"))}
			r := notionRow(n, id, start)
			if !r.At.IsZero() {
				out.Rows = append(out.Rows, r)
			}
		}
		if !asBool(res["has_more"]) {
			return out, nil
		}
		next := str(res, "next_cursor")
		if err = forward(next, seen); err != nil {
			return result{}, err
		}
		req["start_cursor"] = next
	}
}
