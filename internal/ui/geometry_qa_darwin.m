//go:build darwin && cgo && keelnativeqa

#import <Cocoa/Cocoa.h>

// Sample the three button centers in window coordinates on the AppKit thread.
int rexCheckLights(void) {
    __block int result = 0;
    dispatch_sync(dispatch_get_main_queue(), ^{
        for (NSWindow *window in NSApp.windows) {
            BOOL settings = [window.title isEqual:@"Rex Settings"];
            if ((!settings && ![window.title hasPrefix:@"Rex · "]) || !window.isVisible) continue;
            if (settings && ((window.styleMask & NSWindowStyleMaskResizable) ||
                !NSEqualSizes(window.contentMinSize,window.contentMaxSize) ||
                !NSEqualSizes(window.contentView.bounds.size,window.contentMaxSize) ||
                !window.titlebarAppearsTransparent || window.titleVisibility != NSWindowTitleHidden ||
                [window standardWindowButton:NSWindowZoomButton].enabled)) {
                NSLog(@"Unexpected settings geometry: %@, min %@, max %@",NSStringFromSize(window.contentView.bounds.size),NSStringFromSize(window.contentMinSize),NSStringFromSize(window.contentMaxSize));
                result=-1;
                return;
            }
            result++;
            for (NSInteger i=0;i<3;i++) {
                NSButton *button = [window standardWindowButton:i];
                NSRect frame = [button convertRect:button.bounds toView:nil];
                double top = window.contentView.bounds.size.height-NSMidY(frame);
                if (fabs(top-(settings ? 20 : 22))>0.51 || fabs(NSMidX(frame)-(15+frame.size.width/2+i*23))>0.51) {
                    NSLog(@"Unexpected button %ld center: %g, %g", (long)i,NSMidX(frame),top);
                    result=-1;
                    return;
                }
            }
        }
    });
    return result;
}

extern NSMenu *rexBuildMenu(NSString *list, id choice);
int rexSessionMenuWidth(void) {
    __block int width = 0;
    dispatch_sync(dispatch_get_main_queue(), ^{
        NSMenu *menu = rexBuildMenu(@"Rename Session…\nClose Session…", nil);
        if (menu.numberOfItems == 2) width = (int)ceil(menu.size.width);
        [menu release];
    });
    return width;
}
