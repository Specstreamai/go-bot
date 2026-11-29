#!/usr/bin/env python3
"""Export both approved shapes and install one into all clients (default: egg).

Requires Pillow. Editable SVGs and matching 2048px RGBA masters live in
assets/brand; rebuilding the clients does not require any design tools.
"""
import argparse
import math
from pathlib import Path
import shutil
import xml.etree.ElementTree as ET

from PIL import Image, ImageDraw


ROOT = Path(__file__).resolve().parents[1]
SIZE = 1024


def adaptive_layer(symbol):
    """Keep every visible pixel within Android's central 66/108 safe circle."""
    alpha = symbol.getchannel('A')
    center = symbol.width / 2
    radius = 0
    # Measure the contour rather than shrinking the diagonal mark's bounding
    # square unnecessarily. Ignore nearly transparent antialiasing fringes.
    mask = alpha.point(lambda a: 255 if a > 1 else 0)
    for y in range(symbol.height):
        bounds = mask.crop((0, y, symbol.width, y + 1)).getbbox()
        if bounds:
            radius = max(radius, *(math.hypot(x - center, y - center)
                                  for x in (bounds[0], bounds[2])))
    target_radius = SIZE * 33 / 108 * .98
    side = round(symbol.width * target_radius / radius)
    layer = Image.new('RGBA', (SIZE, SIZE))
    scaled = symbol.resize((side, side), Image.Resampling.LANCZOS)
    layer.alpha_composite(scaled, ((SIZE - side) // 2,) * 2)
    return layer


def export_shape(shape):
    output = ROOT / 'assets/app-icons' / shape
    output.mkdir(parents=True, exist_ok=True)
    symbol = Image.open(ROOT / f'assets/brand/{shape}.png').convert('RGBA')
    square = Image.new('RGBA', (SIZE, SIZE), 'white')
    square.alpha_composite(symbol.resize((SIZE, SIZE), Image.Resampling.LANCZOS))
    square = square.convert('RGB')  # Opaque source; the OS supplies the mask.
    square.save(output / 'app-icon.png')
    for size in (512, 192, 64):
        square.resize((size, size), Image.Resampling.LANCZOS).save(output / f'icon-{size}.png')
    # A white App tile with a quiet edge remains visible beside README text,
    # including on GitHub's white page. Keep the approved mark unchanged.
    readme_tile = Image.new('RGBA', (SIZE, SIZE))
    ImageDraw.Draw(readme_tile).rounded_rectangle(
        (4, 4, SIZE - 5, SIZE - 5), radius=208, fill='white',
        outline='#dfe3e8', width=12)
    readme_tile.alpha_composite(symbol.resize((SIZE, SIZE), Image.Resampling.LANCZOS))
    readme_tile.resize((256, 256), Image.Resampling.LANCZOS).save(output / 'readme-icon.png')
    square.save(output / 'favicon.ico', sizes=[(s, s) for s in (16, 32, 48, 64)])

    # Preserve the desktop's rounded tile and transparent outer margin.
    scale = 2
    desktop = Image.new('RGBA', (SIZE * scale,) * 2)
    ImageDraw.Draw(desktop).rounded_rectangle(
        (64 * scale, 64 * scale, 960 * scale, 960 * scale),
        radius=196 * scale, fill='white')
    desktop.alpha_composite(symbol.resize((896 * scale,) * 2, Image.Resampling.LANCZOS),
                            (64 * scale,) * 2)
    desktop = desktop.resize((SIZE, SIZE), Image.Resampling.LANCZOS)
    desktop.save(output / 'desktop-icon.png')
    desktop.save(output / 'desktop-icon.icns', format='ICNS')
    desktop.save(output / 'desktop-icon.ico', sizes=[(s, s) for s in (16, 24, 32, 48, 64, 128, 256)])

    layer = adaptive_layer(symbol)
    layer.save(output / 'adaptive-foreground.png')
    mono = Image.new('RGBA', layer.size, 'black')
    mono.putalpha(layer.getchannel('A'))
    mono.save(output / 'adaptive-monochrome.png')
    shutil.copyfile(ROOT / f'assets/brand/{shape}.svg', output / 'symbol.svg')
    ET.register_namespace('', 'http://www.w3.org/2000/svg')
    vector = ET.parse(output / 'symbol.svg').getroot()
    vector.insert(0, ET.Element('{http://www.w3.org/2000/svg}rect',
                               width='256', height='256', fill='#FFFFFF'))
    (output / 'app-icon.svg').write_text(ET.tostring(vector, encoding='unicode') + '\n')
    return output


def install(output):
    files = {
        'app-icon.png': ['mobile/assets/app-icon.png'],
        'adaptive-foreground.png': ['mobile/assets/adaptive-icon-foreground.png'],
        'adaptive-monochrome.png': ['mobile/assets/adaptive-icon-monochrome.png'],
        'desktop-icon.png': ['desktop/assets/icon.png'],
        'desktop-icon.icns': ['desktop/assets/icon.icns'],
        'desktop-icon.ico': ['desktop/assets/icon.ico'],
        'icon-64.png': ['frontend/src/assets/harness-favicon.png',
                        'desktop/renderer/src/assets/harness-favicon.png'],
    }
    for source, destinations in files.items():
        for destination in destinations:
            shutil.copyfile(output / source, ROOT / destination)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--variant', choices=('egg', 'capsule'), default='egg')
    args = parser.parse_args()
    outputs = {shape: export_shape(shape) for shape in ('egg', 'capsule')}
    install(outputs[args.variant])
    print(f'Exported egg + capsule; installed {args.variant} in mobile, desktop and web.')


if __name__ == '__main__':
    main()
