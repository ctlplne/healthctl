// Local Mac reader. The Go service supplies only private temporary files,
// generated page numbers and fixed operation names. No UI or URLs from a PDF.
#import <PDFKit/PDFKit.h>
#import <ImageIO/ImageIO.h>
#include <tesseract/baseapi.h>
#include <cmath>
#include <memory>
#include <string_view>
#include <vector>

static NSURL *file(const char *path) {
    return [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
}

static int text(NSString *value) {
    NSData *data = [value dataUsingEncoding:NSUTF8StringEncoding];
    if (!data || data.length > (1<<20)) return 1;
    return fwrite(data.bytes, 1, data.length, stdout) == data.length ? 0 : 1;
}

static int recognize(const char *source, std::string_view operation) {
    CGImageSourceRef input = CGImageSourceCreateWithURL((__bridge CFURLRef)file(source), nullptr);
    if (!input) return 1;
    CFStringRef type = CGImageSourceGetType(input);
    if (!type || !(CFEqual(type, CFSTR("public.png")) || CFEqual(type, CFSTR("public.jpeg")))) return 1;
    CGImageRef image = CGImageSourceCreateImageAtIndex(input, 0, nullptr);
    CFRelease(input);
    if (!image) return 1;
    size_t w = CGImageGetWidth(image), h = CGImageGetHeight(image);
    if (w == 0 || h == 0 || w > 24000000/h) return 1;
    std::vector<unsigned char> gray(w*h, 255);
    CGColorSpaceRef space = CGColorSpaceCreateDeviceGray();
    CGContextRef ctx = CGBitmapContextCreate(gray.data(), w, h, 8, w, space, kCGImageAlphaNone);
    CGColorSpaceRelease(space);
    if (!ctx) return 1;
    CGContextDrawImage(ctx, CGRectMake(0, 0, w, h), image);
    CGContextRelease(ctx);
    CGImageRelease(image);

    tesseract::TessBaseAPI api;
    NSString *folder = NSProcessInfo.processInfo.arguments.firstObject.stringByDeletingLastPathComponent;
    if (api.Init(folder.fileSystemRepresentation, "eng", tesseract::OEM_LSTM_ONLY)) return 1;
    api.SetPageSegMode(tesseract::PSM_SINGLE_BLOCK);
    api.SetImage(gray.data(), int(w), int(h), 1, int(w));
    if (api.Recognize(nullptr)) return 1;
    bool tsv = operation == "regions";
    std::unique_ptr<char[]> output(tsv ? api.GetTSVText(0) : api.GetUTF8Text());
    if (!output || strlen(output.get()) > (1<<20)) return 1;
    constexpr const char* header = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n";
    if (tsv && fputs(header, stdout) < 0) return 1;
    if (fputs(output.get(), stdout) < 0) return 1;
    if (operation == "page") {
        // Two C strings from the same recognition. Coordinates are optional
        // and may never displace plain text or exceed the existing pipe cap.
        std::unique_ptr<char[]> regions(api.GetTSVText(0));
        if (regions && strlen(output.get()) + 1 + strlen(header) + strlen(regions.get()) <= (1<<20)) {
            if (fputc(0, stdout) == EOF || fputs(header, stdout) < 0 || fputs(regions.get(), stdout) < 0) return 1;
        }
    }
    return 0;
}

static int render(CGPDFPageRef page, int pixels, const char *destination) {
    CGRect box = CGPDFPageGetBoxRect(page, kCGPDFMediaBox);
    CGFloat w = box.size.width, h = box.size.height;
    if (!std::isfinite(w) || !std::isfinite(h) || w <= 0 || h <= 0) return 1;
    if (CGPDFPageGetRotationAngle(page) % 180 != 0) std::swap(w, h);
    CGFloat edge = std::max(w,h);
    size_t width = std::max(1., ceil(w/edge*pixels));
    size_t height = std::max(1., ceil(h/edge*pixels));
    CGColorSpaceRef space = CGColorSpaceCreateDeviceRGB();
    CGContextRef ctx = CGBitmapContextCreate(nullptr, width, height, 8, width*4, space, kCGImageAlphaPremultipliedLast);
    CGColorSpaceRelease(space);
    if (!ctx) return 1;
    CGRect rect = CGRectMake(0, 0, width, height);
    CGContextSetRGBFillColor(ctx, 1, 1, 1, 1);
    CGContextFillRect(ctx, rect);
    // Core Graphics only scales a page down. Scale the canvas first so OCR
    // and preview coordinates also agree for small, high-resolution pages.
    CGContextScaleCTM(ctx, width/w, height/h);
    CGContextConcatCTM(ctx, CGPDFPageGetDrawingTransform(page, kCGPDFMediaBox,
                      CGRectMake(0, 0, w, h), 0, true));
    CGContextDrawPDFPage(ctx, page);
    CGImageRef image = CGBitmapContextCreateImage(ctx);
    CGContextRelease(ctx);
    if (!image) return 1;
    NSURL *target = [file(destination) URLByAppendingPathExtension:@"png"];
    CGImageDestinationRef writer = CGImageDestinationCreateWithURL((__bridge CFURLRef)target, CFSTR("public.png"), 1, nullptr);
    if (!writer) return 1;
    CGImageDestinationAddImage(writer, image, nullptr);
    bool ok = CGImageDestinationFinalize(writer);
    CFRelease(writer);
    CGImageRelease(image);
    return ok ? 0 : 1;
}

// Look for drawn XObjects (including nested forms) or inline images. In
// doubt, run the separate OCR pass and keep its extra rows uncertain.
static void visual(CGPDFScannerRef, void *info) { *static_cast<bool *>(info) = true; }
static bool mayHaveImage(CGPDFPageRef page) {
    CGPDFContentStreamRef stream = CGPDFContentStreamCreateWithPage(page);
    if (!stream) return true;
    CGPDFOperatorTableRef ops = CGPDFOperatorTableCreate();
    if (!ops) return true;
    CGPDFOperatorTableSetCallback(ops, "Do", visual);
    CGPDFOperatorTableSetCallback(ops, "BI", visual);
    bool seen = false;
    CGPDFScannerRef scanner = CGPDFScannerCreate(stream, ops, &seen);
    if (!scanner) return true;
    bool ok = CGPDFScannerScan(scanner);
    CGPDFScannerRelease(scanner);
    CGPDFOperatorTableRelease(ops);
    CGPDFContentStreamRelease(stream);
    return !ok || seen;
}

int main(int argc, char **argv) {
    @autoreleasepool {
        if (argc < 3) return 1;
        std::string_view operation(argv[1]);
        if (operation == "ocr" || operation == "regions" || operation == "page") {
            return argc == 3 ? recognize(argv[2], operation) : 1;
        }
        PDFDocument *doc = [[PDFDocument alloc] initWithURL:file(argv[2])];
        if (!doc || doc.isEncrypted || !doc.allowsCopying || doc.pageCount == 0) return 1;
        if (operation == "count") return text([NSString stringWithFormat:@"Pages: %lu\n", (unsigned long)doc.pageCount]);
        if (doc.pageCount > 24) return 1;
        if (operation == "images") {
            for (NSUInteger i = 0; i < doc.pageCount; ++i) {
                CGPDFPageRef page = [doc pageAtIndex:i].pageRef;
                if (!page) return 1;
                if (mayHaveImage(page)) printf("%lu\n", (unsigned long)(i+1));
            }
            return 0;
        }
        if (argc < 4) return 1;
        int index = atoi(argv[3]);
        if (index < 1 || index > (int)doc.pageCount) return 1;
        PDFPage *page = [doc pageAtIndex:index-1];
        if (!page.pageRef) return 1;
        if (operation == "text") return text(page.string ?: @"");
        if (operation != "render" || argc != 6) return 1;
        int pixels = atoi(argv[4]);
        if (pixels != 2200 && pixels != 1650) return 1;
        return render(page.pageRef, pixels, argv[5]);
    }
}
