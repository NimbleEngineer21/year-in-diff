"""Play a Year in Diff summary in any terminal."""

import argparse
from pathlib import Path

from render import ascii_card, ascii_only, read_json, select


def play(cards):
    index = 0
    answered = set()
    while 0 <= index < len(cards):
        card = cards[index]
        print(f"\n[{index + 1}/{len(cards)}]\n{ascii_only(ascii_card(card, index in answered))}\n")
        try:
            choice = input("Enter or n: next | p: previous | q: quit | number: quiz answer > ").strip().lower()
        except (EOFError, KeyboardInterrupt):
            return
        if choice == "q":
            return
        if choice == "p":
            index = max(index - 1, 0)
        elif choice == "n" or not choice:
            index += 1
        elif card["layout"] == "quiz" and choice.isdigit():
            answered.add(index)
            print("Correct." if choice == str(card["answer"] + 1) else "Try the highlighted answer.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("summary", type=Path)
    parser.add_argument("--selection", type=Path)
    args = parser.parse_args()
    play(select(read_json(args.summary), read_json(args.selection) if args.selection else None))


if __name__ == "__main__":
    main()
