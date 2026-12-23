"""Shared helpers: load a Khmer font at one weight and shape letter groups with HarfBuzz."""
import io
import uharfbuzz as hb
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont


def load(path, weight):
    font = TTFont(path)
    if "fvar" in font:
        font = instantiateVariableFont(font, {"wght": weight})
    data = io.BytesIO()
    font.save(data)
    return font, hb.Font(hb.Face(hb.Blob(data.getvalue())))


def shape(hbfont, text):
    """Return (advance, [(glyph index, x, y)]) for one letter group."""
    buf = hb.Buffer()
    buf.add_str(text)
    buf.script, buf.language, buf.direction = "Khmr", "km", "ltr"
    hb.shape(hbfont, buf)
    x, placed = 0, []
    for info, pos in zip(buf.glyph_infos, buf.glyph_positions):
        placed.append((info.codepoint, x + pos.x_offset, pos.y_offset))
        x += pos.x_advance
    return x, placed
