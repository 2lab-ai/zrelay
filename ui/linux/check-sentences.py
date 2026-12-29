#!/usr/bin/env python3
"""Compare the words of the window with the source of the engine and with the guide."""
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
ENGINE = HERE.parents[1] / "desktop"
STRING = r'"(?:[^"\\\n]|\\.)*"'
PAIR = rf"({STRING})\s*,\s*({STRING})\s*,?\s*"
SAID = re.compile(rf"(?:\bmsg\(|\bosError\{{)\s*{PAIR}[)}}]")
# An error of a connection: osError{…}, errors.New(msg(…)), fmt.Errorf(msg(…)) and emit(…, msg(…)).
ERROR = re.compile(rf"(?:\bosError\{{|\b(?:New|Errorf)\(msg\(|\bemit\([^()\n]*msg\()\s*{PAIR}[)}}]")
KNOWN = re.compile(rf"\bSAYS\(\s*{PAIR}\)")
# These files make every error of a connection for All apps.
SOURCES = ("ui.go", "tunnel.go", "helper_session.go", "manual_approval.go", "short_code.go")
# Sentences in them that this window never gets.
ELSEWHERE = {
    "Could not restore network settings. Check routes and DNS in macOS.": "connectReason replaces it",
    "The saved phone was kept. Choose Retry to replace it.": "question of the Mac menu",
    "The network helper stopped. Choose Retry.": "connectReason replaces it",
    "Phone approval or connection lost. Check Wi-Fi and allow this Mac again.": "connectReason replaces it",
    "Could not set temporary DNS. Check VPN and DNS settings.": "connectReason replaces it on Linux",
    "Update zRelay on the phone to approve this Mac securely.": "interactiveTunnel.connect replaces it",
    "Code expired, already used or incorrect. Show a new code on the phone.": "six-digit code of the Mac menu",
    "Too many code requests. Try again in one minute.": "six-digit code of the Mac menu",
}


def pairs(pattern, text):
    text = re.sub(r"(?m)^\s*//.*$", "", text)
    return {tuple(re.sub(r"\\(.)", r"\1", part[1:-1]) for part in found) for found in pattern.findall(text)}


def guide(words):
    """The states and buttons in the Linux sections of the guide that the window does not have."""
    text = (HERE.parents[1] / "docs" / "CONNECT.md").read_text(encoding="utf-8")
    for anchor, buttons in (("linux-window", ("Retry", "Pair another phone", "Disconnect")),
                            ("linux-window-ko", ("다시 시도", "다른 휴대폰 등록", "연결 해제"))):
        section = text.partition(f'<a id="{anchor}"></a>')[2].partition("<a id=")[0]
        rows = section.partition("|---|---|\n")[2].partition("\n\n")[0].split("\n")
        states = [state for row in rows for state in re.findall(r"\*\*(.+?)\*\*", row.split("|")[1])] if len(rows) > 5 else []
        if not states:
            yield f"no states in the section {anchor} of the guide"
        yield from (f"{anchor}: the window has no {word!r}" for word in (*states, *buttons) if word not in words)
        yield from (f"{anchor}: the guide does not name {word!r}" for word in buttons if f"**{word}**" not in section)


def main():
    engine = {path.name: path.read_text(encoding="utf-8") for path in ENGINE.glob("*.go") if not path.name.endswith("_test.go")}
    said = set().union(*(pairs(SAID, text) for text in engine.values()))
    errors = {pair for name in SOURCES for pair in pairs(ERROR, engine[name])}
    table = (HERE / "reasons.c").read_text(encoding="utf-8")
    known = pairs(KNOWN, table)
    wrong = []
    # A pattern that no longer fits the source must not pass for agreement.
    if len(said) < 100 or len(errors) < 20 or len(known) != len(re.findall(r"\bSAYS\(\"", table)):
        wrong.append(f"cannot read the source: {len(said)} messages, {len(errors)} errors, {len(known)} known sentences")
    wrong += [f"the engine does not say {en!r} with {ko!r}" for en, ko in sorted(known - said)]
    wrong += [f"the window cannot explain {en!r}" for en, ko in sorted(errors - known) if en not in ELSEWHERE]
    wrong += [f"the engine no longer has {en!r}" for en in ELSEWHERE if en not in {pair[0] for pair in errors}]
    words = {part[1:-1] for name in ("reasons.c", "status.c", "panel.c") for part in re.findall(STRING, (HERE / name).read_text(encoding="utf-8"))}
    wrong += guide(words)
    if wrong:
        sys.exit("\n".join(wrong))
    print(f"Sentences PASS · {len(known)} explained, {len(errors)} errors in {len(SOURCES)} files")


if __name__ == "__main__":
    main()
