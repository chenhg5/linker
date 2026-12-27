// The menu bar speed on two lines: Linker's glyph with the upload speed
// above the download speed, as one template image. A status item's title is
// one line, so the text is drawn into the image; AppKit draws it with the
// system's fixed-width font at the scale of the screen it is on, and
// colours a template like the rest of the menu bar (light, dark, pressed).
//
// Shared by the app (trayspeed_darwin.go) and the tool that renders it for a
// look and measures it (scripts/menubar-preview).
#import <AppKit/AppKit.h>

// linker_speed_font is small enough for two lines in the menu bar's 22 pt.
// It is looked up once and kept: looking it up for every redraw came back
// empty now and then (seen in scripts/menubar-preview), and AppKit throws on
// a missing font. Call it on one thread.
static inline NSFont *linker_speed_font(void) {
	static NSFont *font;
	if (font == nil) {
		font = [NSFont monospacedSystemFontOfSize:9 weight:NSFontWeightMedium];
		if (font == nil) font = [NSFont userFixedPitchFontOfSize:9];
		[font retain];
	}
	return font;
}

// linker_speed_image is icon (a square as high as the menu bar) followed by
// the two lines, or nil without a font. up and down always have the same
// number of characters (traymenu), so the image keeps its width. It is
// autoreleased.
static inline NSImage *linker_speed_image(NSImage *icon, NSString *up, NSString *down, CGFloat height) {
	NSFont *font = linker_speed_font();
	if (font == nil) return nil;
	NSDictionary *attrs = @{NSFontAttributeName : font, NSForegroundColorAttributeName : [NSColor blackColor]};
	CGFloat text = ceil(MAX([up sizeWithAttributes:attrs].width, [down sizeWithAttributes:attrs].width));
	NSImage *image = [NSImage imageWithSize:NSMakeSize(height + text, height)
	                                flipped:NO
	                         drawingHandler:^BOOL(NSRect r) {
		[icon drawInRect:NSMakeRect(0, 0, height, height)];
		// Centred by the height of the digits, not of the line boxes, which
		// leave room for accents and tails that these lines never have.
		CGFloat cap = font.capHeight, gap = 3.5;
		CGFloat low = (height - 2 * cap - gap) / 2;
		// drawAtPoint takes the line box's corner, a descender below the
		// baseline (descender is negative).
		[down drawAtPoint:NSMakePoint(height, low + font.descender) withAttributes:attrs];
		[up drawAtPoint:NSMakePoint(height, low + cap + gap + font.descender) withAttributes:attrs];
		return YES;
	}];
	[image setTemplate:YES];
	return image;
}
