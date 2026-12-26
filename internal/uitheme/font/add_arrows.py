"""Добавляет в NotoSans-Regular и NotoSans-Medium стрелки ← ↑ → ↓ из Inter.

В Noto Sans их нет: Fyne берёт стрелку из запасного шрифта, а вместе с ней и
пробел после неё — получается дыра втрое шире обычного пробела.

Запуск: python3 add_arrows.py <папка theme/font модуля fyne>
"""
import sys

from fontTools.misc.transform import Transform
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont

SCALE = 0.85

src = TTFont(sys.argv[1] + "/Inter-Regular.ttf")
for name, base in (("NotoSans-Regular.ttf", sys.argv[1] + "/NotoSans-Regular.ttf"),
                   ("NotoSans-Medium.ttf", "NotoSans-Medium.ttf")):
    dst = TTFont(base)
    k = SCALE * dst["head"].unitsPerEm / src["head"].unitsPerEm
    glyphs, order = src.getGlyphSet(), dst.getGlyphOrder()
    for code in (0x2190, 0x2191, 0x2192, 0x2193):
        if code in dst.getBestCmap():
            continue
        old, new = src.getBestCmap()[code], "uni%04X" % code
        pen = TTGlyphPen(None)
        glyphs[old].draw(TransformPen(pen, Transform().scale(k)))
        order.append(new)
        glyph = pen.glyph()
        glyph.recalcBounds(dst["glyf"])
        dst["glyf"][new] = glyph
        dst["hmtx"][new] = (round(glyphs[old].width * k), glyph.xMin)
        for table in dst["cmap"].tables:
            if table.isUnicode():
                table.cmap[code] = new
    dst.setGlyphOrder(order)
    dst["maxp"].numGlyphs = len(order)
    dst.save(name)
