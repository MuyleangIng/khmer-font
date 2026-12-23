"""Write internal/khmer/pieces.txt: every letter group and how many columns it takes.

The order decides the code points, so the converter and all fonts share this file.
Usage: python tools/make_pieces.py khmerdict.txt KantumruyPro.ttf internal/khmer/pieces.txt
"""
import collections, math, re, sys
from khmer_common import load, shape

COENG = "\u17d2"
BASES = [chr(c) for c in range(0x1780, 0x17B4)]
CLUSTER = re.compile("[\u1780-\u17b3](?:[\u17c9-\u17d1]*\u17d2[\u1780-\u17b3])*[\u17b6-\u17d1\u17dd]*")
SPLIT = re.compile("(.(?:\u17d2.)*)(.*)")
LIMIT = 0xFFFE - 1  # private use plane 16

dict_path, font_path, out = sys.argv[1:]
_, hbfont = load(font_path, 400)
seen = collections.Counter()
for line in open(dict_path, encoding="utf-8-sig"):
    if not line.lstrip().startswith("#"):
        seen.update(CLUSTER.findall(line.split("\t")[0].replace("\u200b", "")))

tails, stacks = collections.Counter(), collections.Counter()
for group, n in seen.items():
    m = SPLIT.fullmatch(group)
    if m and COENG not in m[2]:
        stacks[m[1]] += n
        tails[m[2]] += n

groups = dict.fromkeys(BASES)
singles = [*range(0x17B6, 0x17D4), *range(0x17D4, 0x17DE), *range(0x17E0, 0x17EA),
           *range(0x17F0, 0x17FA), *range(0x19E0, 0x1A00)]
groups.update(dict.fromkeys(map(chr, singles)))          # signs, punctuation, digits, lone marks
groups.update(dict.fromkeys(g for g, _ in seen.most_common()))
vowels = [chr(c) for c in range(0x17B6, 0x17C6)]
basic = ["", COENG] + vowels + [v + s for v in [""] + vowels for s in "\u17c6\u17c7\u17c8\u17cb"]
common = [t for t, _ in tails.most_common(110)]
for base in BASES[:35]:
    groups.update(dict.fromkeys(base + t for t in basic + common))
for stack, _ in stacks.most_common():
    groups.update(dict.fromkeys(stack + t for t in ["", COENG] + vowels + common[:32]))

used, lines = 0, []
for group in groups:
    width, _ = shape(hbfont, group)
    cols = max(1, math.ceil(width * 0.78 / 600))
    if used + cols > LIMIT:
        sys.exit("too many pieces")
    used += cols
    lines.append(f"{group}\t{cols}\n")
open(out, "w", encoding="utf-8").writelines(lines)
print(f"{len(lines)} groups, {used} pieces")
