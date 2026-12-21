#!/usr/bin/env bash
set -euo pipefail
usage() { echo "Usage: $0 INPUT.msi OUTPUT.msi [LICENSE]" >&2; exit 2; }
[[ $# -ge 2 && $# -le 3 ]] || usage
input=$1
output=$2
if [[ $# -eq 3 ]]; then license=$3; else license="$(dirname "$0")/../LICENSE"; fi
[[ -f "$input" ]] || { echo "Input MSI not found: $input" >&2; exit 1; }
[[ -f "$license" ]] || { echo "License file not found: $license" >&2; exit 1; }
[[ "$input" != "$output" ]] || { echo "Input and output MSI paths must differ." >&2; exit 1; }
command -v msibuild >/dev/null || { echo "msibuild is required (install msitools)." >&2; exit 1; }
command -v msiinfo >/dev/null || { echo "msiinfo is required (install msitools)." >&2; exit 1; }
command -v python3 >/dev/null || { echo "python3 is required." >&2; exit 1; }
mkdir -p "$(dirname "$output")"
cp -- "$input" "$output"
tmp=$(mktemp -d)
cleanup() {
  status=$?
  rm -rf "$tmp"
  if [[ $status -ne 0 ]]; then rm -f -- "$output"; fi
}
trap cleanup EXIT
msiinfo suminfo "$input" | grep -E '^(Template|Revision number \(UUID\)):' > "$tmp/before-suminfo.txt"
for table in Property CustomAction InstallUISequence InstallExecuteSequence; do
  msiinfo export "$input" "$table" > "$tmp/before-$table.idt"
done
python3 - "$license" "$tmp/update.sql" <<'PY'
import pathlib
import sys
license_path, sql_path = map(pathlib.Path, sys.argv[1:])
text = license_path.read_text(encoding="utf-8").strip()
if not text:
    raise SystemExit("License file is empty.")
def rtf_escape(value: str) -> str:
    out = []
    for char in value:
        code = ord(char)
        if char == "\\":
            out.append("\\\\")
        elif char == "{":
            out.append(r"\{")
        elif char == "}":
            out.append(r"\}")
        elif char == "\n":
            out.append(r"\par ")
        elif char == "\r":
            continue
        elif char == "\t":
            out.append(r"\tab ")
        elif 0x20 <= code <= 0x7e:
            out.append(char)
        elif code < 0x20:
            out.append(" ")
        else:
            signed = code if code <= 32767 else code - 65536
            out.append(f"\\u{signed}?")
    return r"{\rtf1\ansi\deff0\viewkind4\uc1{\fonttbl{\f0\fnil Segoe UI;}}\pard\f0\fs18 " + "".join(out) + "}"
rtf = rtf_escape(text)
sql_value = rtf.replace("'", "''")
sql_path.write_text(
    "UPDATE `Control` SET `Type`='ScrollableText', `Text`='" + sql_value +
    "' WHERE `Dialog_`='WelcomeDlg' AND `Control`='License';\n",
    encoding="utf-8",
)
PY
sql=$(cat "$tmp/update.sql")
msibuild "$output" -q "$sql"
msiinfo export "$output" Control > "$tmp/Control.idt"
python3 - "$tmp/Control.idt" <<'PY'
import pathlib
import sys
rows = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8", errors="replace").splitlines()
if len(rows) < 4:
    raise SystemExit("Control table export is incomplete.")
headers = rows[0].split("\t")
try:
    dialog_i, control_i = headers.index("Dialog_"), headers.index("Control")
    type_i, text_i = headers.index("Type"), headers.index("Text")
except ValueError as exc:
    raise SystemExit(f"Unexpected Control table schema: {exc}")
data_rows = [line.split("\t") for line in rows[3:] if line]
matches = [row for row in data_rows if len(row) > max(dialog_i, control_i, type_i, text_i)
           and row[dialog_i] == "WelcomeDlg" and row[control_i] == "License"]
if len(matches) != 1:
    raise SystemExit(f"Expected one WelcomeDlg.License row, found {len(matches)}.")
row = matches[0]
if row[type_i] != "ScrollableText" or not row[text_i].startswith(r"{\rtf1"):
    raise SystemExit("Enhanced license control is not ScrollableText with RTF content.")
PY
msiinfo suminfo "$output" | grep -E '^(Template|Revision number \(UUID\)):' > "$tmp/after-suminfo.txt"
if ! cmp -s "$tmp/before-suminfo.txt" "$tmp/after-suminfo.txt"; then
  echo "MSI enhancement unexpectedly changed summary information or package identity." >&2
  exit 1
fi
for table in Property CustomAction InstallUISequence InstallExecuteSequence; do
  msiinfo export "$output" "$table" > "$tmp/after-$table.idt"
  if ! cmp -s "$tmp/before-$table.idt" "$tmp/after-$table.idt"; then
    echo "MSI enhancement unexpectedly changed $table." >&2
    exit 1
  fi
done
echo "Enhanced MSI created: $output"
echo "Verified: scrollable RTF license; summary identity, properties, custom actions, and install sequences preserved."
