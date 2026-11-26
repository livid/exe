#!/usr/bin/env python3
"""The desktop patterns of Mac OS 9.2.2, out of the guest's own disk.

Apple menu → Appearance on the desk offers the patterns the Appearance
control panel's Desktop tab offers in the Mac OS 9 guest, name for name and
pixel for pixel. This script is how they were taken: it reads a raw copy of
the guest's disk and writes one PNG tile a pattern, and patterns.json, into
internal/server/ui/patterns/.

    qemu-img convert -U -O raw ~/.exe/mac-os9/macos9.qcow2 /scratch/os9.raw
    python3 -I docs/os9-patterns.py /scratch/os9.raw internal/server/ui/patterns

(-U reads the disk while the guest runs; nothing it reads changes then.)

The panel lists every named pattern it finds in three places:
  - the Appearance control panel's 'ppat' resources (44, Bondi among them),
  - the System file's 'ppat' 16, "Mac OS Default", the desk's own,
  - the themes in Appearance:Theme Files, each a 'scen' resource: a flattened
    Collection Manager collection whose 'patn' item names the theme's pattern
    and whose 'patt' item is that pattern, a 'ppat' as it would be stored.
Patterns met under one name more than once are one pattern (the script
stops if two differ). The panel showed 68 on 2026-11-25, and so does this.

A 'ppat' (Inside Macintosh: Imaging With QuickDraw, 4-102) is a PixPat
record, then a PixMap, then the pixels and a colour table. The desk's
patterns are type 1 (a pixel map): 1, 2, 4 or 8 bits of index into the
table, or 32-bit direct pixels (xRGB) for the theme's Lollipops. Checked
against the guest's own preview (the panel draws a tile at 1:1): 0 pixels
of 24,552 differ for an 8-, 4-, 2- and 32-bit pattern and the 4x4 one.
"""
import json, re, struct, sys
from pathlib import Path
from PIL import Image

U16 = lambda b, o: struct.unpack_from('>H', b, o)[0]
U32 = lambda b, o: struct.unpack_from('>I', b, o)[0]
U64 = lambda b, o: struct.unpack_from('>Q', b, o)[0]


class HFSPlus:
    """An HFS+ volume, inside an HFS wrapper and an Apple partition map if
    the disk has them: the catalog by path, and a file's resource fork."""

    def __init__(self, path):
        self.f = open(path, 'rb')
        self.off = 0
        self.f.seek(512)
        pm = self.f.read(512)
        if pm[:2] == b'PM':
            for i in range(1, U32(pm, 4) + 1):
                self.f.seek(i * 512)
                p = self.f.read(512)
                if p[48:80].split(b'\0')[0] == b'Apple_HFS':
                    self.off = U32(p, 8) * 512
                    break
        vh = self.read(1024, 512)
        if vh[:2] == b'BD':  # the HFS wrapper: the embedded volume's place
            assert vh[124:126] == b'H+', 'an HFS volume with no HFS+ inside'
            self.off += U16(vh, 28) * 512 + U16(vh, 126) * U32(vh, 20)
            vh = self.read(1024, 512)
        assert vh[:2] == b'H+', 'not an HFS+ volume'
        self.block = U32(vh, 40)
        self.overflow = {}
        ext = self.fork(vh[192:272])
        for key, rec in self.leaves(ext):
            # extents key: length, fork type, pad, file id, start block
            self.overflow[(U32(key, 4), key[2], U32(key, 8))] = rec[:64]
        self.files = {}
        folders = {}
        records = []
        for key, rec in self.leaves(self.fork(vh[272:352])):
            parent = U32(key, 2)
            name = key[8:8 + 2 * U16(key, 6)].decode('utf-16-be')
            kind = U16(rec, 0)
            if kind == 1:
                folders[U32(rec, 8)] = (parent, name)
            elif kind == 2:
                records.append((parent, name, U32(rec, 8), rec[:248]))

        def where(i):
            if i in (1, 2):
                return ''
            parent, name = folders[i]
            return where(parent) + '/' + name
        for parent, name, fid, rec in records:
            self.files[where(parent) + '/' + name] = (fid, rec)

    def read(self, at, n):
        self.f.seek(self.off + at)
        return self.f.read(n)

    def leaves(self, tree):
        """Every record of a B-tree's leaf nodes: (key, data)."""
        size = U16(tree, 32)
        for n in range(0, len(tree), size):
            if tree[n + 8] != 0xFF:  # kind -1, a leaf
                continue
            for i in range(U16(tree, n + 10)):
                k = n + U16(tree, n + size - 2 * (i + 1))
                kl = U16(tree, k)
                yield tree[k:k + kl + 2], tree[k + kl + 2:k + kl + 2 + 248]

    def fork(self, fd, fid=None, kind=0):
        size, out, blocks = U64(fd, 0), b'', 0
        for i in range(8):
            start, count = struct.unpack_from('>II', fd, 16 + 8 * i)
            if count:
                out += self.read(start * self.block, count * self.block)
                blocks += count
        while len(out) < size:
            ext = self.overflow[(fid, kind, blocks)]
            for i in range(8):
                start, count = struct.unpack_from('>II', ext, 8 * i)
                if count:
                    out += self.read(start * self.block, count * self.block)
                    blocks += count
        return out[:size]

    def resources(self, path, rtype):
        """[(id, name, bytes)] of one type in a file's resource fork."""
        fid, rec = self.files[path]
        fork = self.fork(rec[168:248], fid, 0xFF)
        data, rmap = U32(fork, 0), U32(fork, 4)
        m = fork[rmap:rmap + U32(fork, 12)]
        types, names = U16(m, 24), U16(m, 26)
        out = []
        for t in range(U16(m, types) + 1):
            e = types + 2 + 8 * t
            if m[e:e + 4] != rtype.encode('mac_roman'):
                continue
            refs = types + U16(m, e + 6)
            for r in range(U16(m, e + 4) + 1):
                ref = m[refs + 12 * r:refs + 12 * r + 12]
                rid, noff = struct.unpack('>hH', ref[:4])
                at = data + U32(b'\0' + ref[5:8], 0)
                name = ''
                if noff != 0xFFFF:
                    p = names + noff
                    name = m[p + 1:p + 1 + m[p]].decode('mac_roman')
                out.append((rid, name, fork[at + 4:at + 4 + U32(fork, at)]))
        return out


def collection(d):
    """A flattened collection ('scen'): {tag: data}. A header of 12 bytes
    whose last word counts the items, 16 bytes an item (tag, id,
    attributes, offset), then the data, each an item's length and bytes."""
    count = U32(d, 8)
    base = 12 + 16 * count
    items = {}
    for k in range(count):
        e = 12 + 16 * k
        at = base + U32(d, e + 12)
        items[d[e:e + 4].decode('mac_roman')] = d[at + 4:at + 4 + U32(d, at)]
    return items


def ppat(p):
    """A 'ppat' as an RGB picture of one tile."""
    pattype, pmap, pdata = struct.unpack_from('>HII', p, 0)
    assert pattype == 1, f'pattern type {pattype}'
    m = p[pmap:pmap + 50]
    rowbytes = U16(m, 4) & 0x3FFF
    top, left, bottom, right = struct.unpack_from('>hhhh', m, 6)
    w, h = right - left, bottom - top
    assert U16(m, 16) == 0, 'packed pixels'
    depth = U16(m, 32)
    px = p[pdata:pdata + rowbytes * h]
    assert len(px) == rowbytes * h
    img = Image.new('RGB', (w, h))
    if depth == 32:
        assert (U16(m, 34), U16(m, 36)) == (3, 8)
        img.putdata([tuple(px[y * rowbytes + 4 * x + 1:y * rowbytes + 4 * x + 4])
                     for y in range(h) for x in range(w)])
        return img
    ct = p[U32(m, 42):]
    flags = U16(ct, 4)
    table = {}
    for i in range(U16(ct, 6) + 1):
        v, r, g, b = struct.unpack_from('>HHHH', ct, 8 + 8 * i)
        table[i if flags & 0x8000 else v] = (r >> 8, g >> 8, b >> 8)
    per = 8 // depth
    img.putdata([table[px[y * rowbytes + x // per] >> (8 - depth * (x % per + 1)) & ((1 << depth) - 1)]
                 for y in range(h) for x in range(w)])
    return img


def main(disk, out):
    v = HFSPlus(disk)
    found = {}

    def add(name, data):
        img = ppat(data)
        if name in found:
            assert found[name][0].tobytes() == img.tobytes(), f'two patterns named {name}'
            return
        found[name] = (img, len(data))

    for _, name, data in v.resources('/System Folder/Control Panels/Appearance', 'ppat'):
        add(name, data)
    for rid, name, data in v.resources('/System Folder/System', 'ppat'):
        if name:  # 16, the desk's; the unnamed are not the panel's
            add(name, data)
    for theme in ('Apple platinum', 'Ensemble Themes'):
        for _, _, data in v.resources('/System Folder/Appearance/Theme Files/' + theme, 'scen'):
            it = collection(data)
            if 'patt' in it and it.get('patn'):
                add(it['patn'][1:1 + it['patn'][0]].decode('mac_roman'), it['patt'])

    out = Path(out)
    out.mkdir(parents=True, exist_ok=True)
    listing = []
    for name in sorted(found):  # the panel's order
        img, size = found[name]
        slug = re.sub(r'[^a-z0-9]+', '-', name.lower()).strip('-')
        colours = img.getcolors(256)
        if colours:  # an indexed PNG, the same pixels in less room
            pal = Image.new('P', img.size)
            pal.putpalette([c for _, rgb in colours for c in rgb])
            index = {rgb: i for i, (_, rgb) in enumerate(colours)}
            pal.putdata([index[p] for p in img.getdata()])
            assert pal.convert('RGB').tobytes() == img.tobytes()
            img = pal
        img.save(out / (slug + '.png'), optimize=True)
        listing.append({'id': slug, 'name': name, 'w': img.width, 'h': img.height, 'bytes': size})
    (out / 'patterns.json').write_text(
        '[\n' + ',\n'.join(json.dumps(p, ensure_ascii=False) for p in listing) + '\n]\n')
    print(len(listing), 'patterns in', out)


if __name__ == '__main__':
    if len(sys.argv) != 3:
        sys.exit('usage: os9-patterns.py DISK.raw OUTDIR')
    main(sys.argv[1], sys.argv[2])
