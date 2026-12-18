#!/usr/bin/env python3
"""Composes the README hero: the desktop window screenshot with two iPhone
screens from the iOS screenshot pipeline (fixture data only) in a drawn
device frame, overlapping its lower right corner.

    python3 scripts/readme-hero.py --mac docs/assets/linker-home-en.png \
        --phones ios/build/screenshots/01-home-connected-light.png \
                 ios/build/screenshots/18-data-usage-light.png \
        --out docs/assets/linker-hero-en.webp

The phone PNGs come from `make ios-screenshots` (or the CI ios-screenshots
artifact): 1179 x 2556, iPhone 16 at 3x. The desktop screenshot already has
its window shadow on a transparent background. Needs Pillow.
"""
import argparse

from PIL import Image, ImageDraw, ImageFilter

WIDTH = 2000          # output width
MAC_WIDTH = 1640      # the desktop window, from the left edge
PHONE_HEIGHT = 900    # each phone, frame included
BEZEL = 0.022         # bezel, as a share of the phone's height
RADIUS = 0.115        # outer corner radius, as a share of the phone's width
FRAME = (28, 28, 30, 255)
EDGE = (88, 88, 94, 255)


def rounded_mask(size, radius):
    m = Image.new("L", size, 0)
    ImageDraw.Draw(m).rounded_rectangle((0, 0, size[0] - 1, size[1] - 1), radius=radius, fill=255)
    return m


def phone(screen_path):
    """A screen in a graphite frame with a thin edge and a Dynamic Island."""
    shot = Image.open(screen_path).convert("RGBA")
    h = PHONE_HEIGHT
    bezel = round(h * BEZEL)
    sh = h - 2 * bezel
    sw = round(shot.width * sh / shot.height)
    w = sw + 2 * bezel
    r = round(w * RADIUS)
    body = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(body)
    d.rounded_rectangle((0, 0, w - 1, h - 1), radius=r, fill=FRAME, outline=EDGE, width=3)
    screen = shot.resize((sw, sh), Image.LANCZOS)
    body.paste(screen, (bezel, bezel), rounded_mask((sw, sh), r - bezel))
    # Dynamic Island.
    iw, ih = round(sw * 0.31), round(sw * 0.09)
    ix, iy = (w - iw) // 2, bezel + round(sh * 0.014)
    d.rounded_rectangle((ix, iy, ix + iw, iy + ih), radius=ih // 2, fill=(0, 0, 0, 255))
    return body


def with_shadow(img, blur=28, offset=(0, 18), alpha=70):
    """img on a larger transparent canvas with a soft shadow under it."""
    pad = blur * 3
    out = Image.new("RGBA", (img.width + 2 * pad, img.height + 2 * pad), (0, 0, 0, 0))
    shadow = Image.new("RGBA", out.size, (0, 0, 0, 0))
    a = img.split()[3].point(lambda v: v * alpha // 255)
    shadow.paste((10, 10, 11, 255), (pad + offset[0], pad + offset[1]), a)
    out = Image.alpha_composite(out, shadow.filter(ImageFilter.GaussianBlur(blur)))
    out.alpha_composite(img, (pad, pad))
    return out, pad


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--mac", required=True)
    p.add_argument("--phones", nargs=2, required=True, help="front phone, then the one behind it")
    p.add_argument("--out", required=True)
    p.add_argument("--quality", type=int, default=86)
    a = p.parse_args()

    mac = Image.open(a.mac).convert("RGBA")
    mac = mac.resize((MAC_WIDTH, round(mac.height * MAC_WIDTH / mac.width)), Image.LANCZOS)
    front, front_pad = with_shadow(phone(a.phones[0]))
    back, back_pad = with_shadow(phone(a.phones[1]), alpha=55)

    pw = front.width - 2 * front_pad
    # The back phone peeks out on the right, a little higher; the front
    # phone overlaps the window's lower right corner.
    back_x = WIDTH - pw - 10
    front_x = back_x - round(pw * 0.62)
    back_y = round(mac.height * 0.18)
    front_y = back_y + 70
    height = max(mac.height, front_y + PHONE_HEIGHT + 40)

    canvas = Image.new("RGBA", (WIDTH, height), (0, 0, 0, 0))
    canvas.alpha_composite(mac, (0, 0))
    canvas.alpha_composite(back, (back_x - back_pad, back_y - back_pad))
    canvas.alpha_composite(front, (front_x - front_pad, front_y - front_pad))
    canvas = canvas.crop(canvas.getbbox())

    if a.out.endswith(".webp"):
        canvas.save(a.out, "WEBP", quality=a.quality, method=6)
    else:
        canvas.save(a.out, optimize=True)
    print(f"{a.out}: {canvas.width} x {canvas.height}")


if __name__ == "__main__":
    main()
