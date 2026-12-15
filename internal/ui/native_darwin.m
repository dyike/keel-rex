//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <objc/runtime.h>
#import "_cgo_export.h"

static NSWindow *findRexWindow(NSString *title) {
    for (NSWindow *w in NSApp.windows) if ([w.title isEqualToString:title]) return w;
    return nil;
}

static NSDragOperation rexEntered(id self, SEL cmd, id<NSDraggingInfo> info) {
    return NSDragOperationCopy;
}
static BOOL rexDrop(id self, SEL cmd, id<NSDraggingInfo> info) {
    NSWindow *w = info.draggingDestinationWindow;
    NSPoint p = info.draggingLocation;
    NSArray *urls = [info.draggingPasteboard readObjectsForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}];
    NSMutableArray *paths = [NSMutableArray array];
    for (NSURL *url in urls) {
        if ([url.path rangeOfCharacterFromSet:[NSCharacterSet newlineCharacterSet]].location == NSNotFound) [paths addObject:url.path];
    }
    if (!paths.count) return NO;
    rexFiles((char *)w.title.UTF8String,(char *)[paths componentsJoinedByString:@"\n"].UTF8String,p.x,w.contentView.bounds.size.height-p.y);
    return YES;
}
void rexAttach(char *name) {
    NSString *title = [[NSString alloc] initWithUTF8String:name];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *w = findRexWindow(title);
        if (!w) return;
        Class cls = [w.delegate class];
        class_addMethod(cls,@selector(draggingEntered:),(IMP)rexEntered,"Q@:@");
        class_addMethod(cls,@selector(performDragOperation:),(IMP)rexDrop,"B@:@");
        [w registerForDraggedTypes:@[NSPasteboardTypeFileURL]];
        if ([title isEqual:@"Rex · Quick Terminal"]) {
            w.level = NSFloatingWindowLevel;
            w.collectionBehavior |= NSWindowCollectionBehaviorMoveToActiveSpace;
            [NSApp activateIgnoringOtherApps:YES];
            [w makeKeyAndOrderFront:nil];
        }
    });
    [title release];
}
void rexToggle(char *name) {
    NSString *title = [[NSString alloc] initWithUTF8String:name];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *w = findRexWindow(title);
        if (w.isKeyWindow && NSApp.isActive) [w orderOut:nil];
        else { [NSApp activateIgnoringOtherApps:YES]; [w makeKeyAndOrderFront:nil]; }
    });
    [title release];
}
static OSStatus rexPressed(EventHandlerCallRef next, EventRef event, void *ctx) {
    EventHotKeyID key;
    if (GetEventParameter(event,kEventParamDirectObject,typeEventHotKeyID,NULL,sizeof key,NULL,&key)==noErr && key.signature=='RXKL') {
        rexShortcut(0);
        return noErr;
    }
    return eventNotHandledErr;
}
void rexHotkey(int enabled) {
    dispatch_async(dispatch_get_main_queue(), ^{
        static EventHotKeyRef hotkey;
        static EventHandlerRef handler;
        if (!enabled) {
            if (hotkey) UnregisterEventHotKey(hotkey);
            hotkey = NULL;
            return;
        }
        if (hotkey) return;
        EventTypeSpec ev = {kEventClassKeyboard,kEventHotKeyPressed};
        if (!handler && InstallApplicationEventHandler(rexPressed,1,&ev,NULL,&handler)!=noErr) { rexShortcut(1); return; }
        EventHotKeyID ident = {'RXKL',1};
        if (RegisterEventHotKey(kVK_Space,controlKey|optionKey,ident,GetApplicationEventTarget(),0,&hotkey)!=noErr) rexShortcut(1);
    });
}
@interface RexChoice : NSObject
@property NSInteger index;
@end
@implementation RexChoice
- (void)choose:(NSMenuItem *)sender { self.index=sender.tag; }
@end
NSMenu *rexBuildMenu(NSString *list, id choice) {
    NSMenu *menu = [[NSMenu alloc] initWithTitle:@""];
    for (NSString *label in [list componentsSeparatedByString:@"\n"]) {
        NSMenuItem *item = [menu addItemWithTitle:label action:@selector(choose:) keyEquivalent:@""];
        item.tag=menu.numberOfItems-1;
        item.target=choice;
        if (@available(macOS 11.0, *)) {
            NSString *symbol = nil;
            if ([label isEqualToString:@"Rename Session…"]) symbol = @"pencil";
            if ([label isEqualToString:@"Close Session…"]) symbol = @"trash";
            if (symbol) item.image = [NSImage imageWithSystemSymbolName:symbol accessibilityDescription:nil];
        }
    }
    return menu;
}
void rexMenu(char *items, uintptr_t handle) {
    NSString *list = [[NSString alloc] initWithUTF8String:items];
    dispatch_async(dispatch_get_main_queue(), ^{
        RexChoice *choice = [RexChoice new];
        choice.index=-1;
        NSMenu *menu = rexBuildMenu(list, choice);
        [menu popUpMenuPositioningItem:nil atLocation:NSEvent.mouseLocation inView:nil];
        rexChosen(handle,(int)choice.index);
        [menu release];
        [choice release];
    });
    [list release];
}

// Limit appearance changes to the compositor. A change to NSApp.appearance
// causes AppKit to reposition the standard buttons before the next layout.
void rexAppearance(int mode) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSAppearance *appearance = nil;
        if (mode == 1) appearance = [NSAppearance appearanceNamed:NSAppearanceNameAqua];
        if (mode == 2) appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        for (NSWindow *window in NSApp.windows) {
            if ([window.title hasPrefix:@"Rex · "] || [window.title isEqual:@"Rex Settings"]) {
                window.contentView.appearance = appearance;
            }
        }
    });
}

void rexFixSettingsSize(int width, int height) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *window = findRexWindow(@"Rex Settings");
        if (!window) return;
        window.styleMask &= ~NSWindowStyleMaskResizable;
        window.collectionBehavior = (window.collectionBehavior & ~NSWindowCollectionBehaviorFullScreenPrimary) | NSWindowCollectionBehaviorFullScreenNone;
        NSSize size = NSMakeSize(width, height);
        window.contentMinSize = size;
        window.contentMaxSize = size;
        [window setContentSize:size];
        [window standardWindowButton:NSWindowZoomButton].enabled = NO;
    });
}

void rexAgentFeedback(int count) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (count < 0) { [[NSSound soundNamed:@"Glass"] play]; return; }
        NSApp.dockTile.badgeLabel = count ? [NSString stringWithFormat:@"%d",count] : nil;
    });
}
