"""Confere a separação de blocos no código próprio. Use --fix para corrigir."""
import argparse
import io
import re
import subprocess
import tokenize
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
EXTENSIONS = {".go", ".cs", ".php", ".js", ".css", ".ps1", ".py"}

CONTROL = re.compile(r"^(?:if|foreach|for|while|switch|match|try|select|with)\b")
CONTINUATION = re.compile(r"^(?:else\b|elseif\b|catch\b|finally\b|except\b|elif\b|[}\])])")


def masked_lines(source, suffix):
    """Ignora strings, comentários e HTML antes de analisar as chaves."""
    chars = list(source)
    active = suffix != ".php"
    quote = None
    comment = None
    i = 0

    while i < len(source):
        if not active:
            if source.startswith("<?", i):
                active = True

            else:
                if chars[i] != "\n":
                    chars[i] = " "

                i += 1
                continue

        if quote or comment:
            delimiter = quote or comment

            if source.startswith(delimiter, i):
                for n in range(len(delimiter)):
                    chars[i + n] = " "

                i += len(delimiter)
                quote = comment = None
                continue

            if quote and source[i] == "\\" and delimiter != "`":
                chars[i] = " "
                i += 1

                if i < len(source) and source[i] != "\n":
                    chars[i] = " "

            elif source[i] != "\n":
                chars[i] = " "

            i += 1
            continue

        if suffix == ".php" and source.startswith("?>", i):
            active = False
            chars[i:i + 2] = [" ", " "]
            i += 2
            continue

        if source.startswith("//", i) or (source[i] == "#" and suffix in {".php", ".ps1"}):
            end = source.find("\n", i)
            end = len(source) if end < 0 else end
            chars[i:end] = " " * (end - i)
            i = end
            continue

        if source.startswith("/*", i):
            comment = "*/"
            chars[i:i + 2] = [" ", " "]
            i += 2
            continue

        if source.startswith('"""', i):
            quote = '"""'

        elif source[i] in "\"'`":
            quote = source[i]

        if quote:
            chars[i:i + len(quote)] = " " * len(quote)
            i += len(quote)
            continue

        i += 1

    return "".join(chars).splitlines()


def gaps(source, suffix):
    original = source.splitlines()
    required = set()

    if suffix == ".py":
        tokens = list(tokenize.generate_tokens(io.StringIO(source).readline))

        for token in tokens:
            if token.type == tokenize.DEDENT:
                index = token.start[0] - 1

                if 0 < index < len(original) and original[index - 1].strip() and not CONTINUATION.match(original[index].strip()):
                    required.add(index)

        code = original

    else:
        code = masked_lines(source, suffix)

    for index in range(1, len(code)):
        previous, current = code[index - 1].strip(), code[index].strip()

        if not original[index - 1].strip() or not current or CONTINUATION.match(current):
            continue

        if re.search(r"}\s*(?:\([^{}]*\))?[);]*$", previous):
            required.add(index)

        if CONTROL.match(current) and previous and not previous.endswith(("{", ":", "(", "[", ",")):
            required.add(index)

    return required


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fix", action="store_true")
    options = parser.parse_args()
    files = subprocess.check_output(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard", "-z"], cwd=ROOT
    ).decode().split("\0")
    changed = 0

    for name in sorted(set(files)):
        path = ROOT / name

        if path.suffix not in EXTENSIONS or not path.is_file():
            continue

        raw = path.read_bytes()
        source = raw.decode("utf-8-sig")
        required = gaps(source, path.suffix)

        if not required:
            continue

        changed += 1
        print(f"{name}: {len(required)} linha(s)")

        if options.fix:
            lines = source.splitlines()
            result = "\n".join(("\n" if i in required else "") + line for i, line in enumerate(lines)) + "\n"
            newline = "\r\n" if b"\r\n" in raw else "\n"
            encoded = result.replace("\n", newline).encode("utf-8")
            path.write_bytes((b"\xef\xbb\xbf" if raw.startswith(b"\xef\xbb\xbf") else b"") + encoded)

    print(f"{changed} arquivo(s) {'corrigidos' if options.fix else 'com pendências'}.")
    return 0 if options.fix or not changed else 1


if __name__ == "__main__":
    raise SystemExit(main())
