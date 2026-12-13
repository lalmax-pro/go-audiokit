"""Pack codewords and frequency boundaries measured by the LC probes."""
from pathlib import Path
import sys

raw = Path(sys.argv[1])
books = [{} for _ in range(12)]
radix = [121, 3, 3, 3, 3, 9, 9, 8, 8, 13, 13, 17]

for line in (raw / "words").read_text().splitlines():
    book, code, length, *values = map(int, line.split())
    if book == 0:
        index = values[0] + 60
    else:
        index = 0
        width = 4 if book < 5 else 2
        base = radix[book]
        bias = base // 2 if book in (1, 2, 5, 6) else 0
        for q in values[:width]:
            assert 0 <= q + bias < base
            index = index * base + q + bias
    assert index not in books[book], (book, index)
    assert 0 <= code < (1 << length)
    books[book][index] = (1 << length) | code

print("// AAC-LC wire parameters measured from synthetic access units.")
print("// See docs/aac-parameters.md for the measurement and validation procedure.")
print("package aac\n")
print("// Each value is a leading one followed by the Huffman code, in lexical tuple order.")
print("var words = [12][]uint32{")
for i, entries in enumerate(books):
    assert len(entries) == (121 if not i else radix[i] ** (4 if i < 5 else 2))
    print("{ //", i)
    for k in range(0, len(entries), 10):
        print("".join(hex(entries[j]) + "," for j in range(k, min(k + 10, len(entries)))))
    print("},")
print("}")

names = {}
pairs = {}
for line in (raw / "offsets").read_text().splitlines():
    rate, short, *limits = map(int, line.split())
    assert limits[-1] == [1024, 128][short]
    edges = tuple(limits)
    if edges not in names:
        names[edges] = ["longBands", "shortBands"][short] + str(rate)
        print("var", names[edges], "=[]int{0," + ",".join(map(str, edges)) + "}")
    assert (rate, short) not in pairs
    pairs[rate, short] = names[edges]
print("var bandEdges = [13][2][]int{")
for rate in range(13):
    print("{" + pairs[rate, 0] + "," + pairs[rate, 1] + "},")
print("}")
