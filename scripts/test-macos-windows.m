// Exercise the production AppKit views without starting a daemon or changing
// desktop appearance. These fixture checks are not live-transfer evidence.
#import <Cocoa/Cocoa.h>
#import "../internal/desktop/ui/windows_darwin.m"

static NSMutableArray<NSString *> *actions;
void GSDispatchWindowAction(const char *action) { [actions addObject:[NSString stringWithUTF8String:action]]; }
static void check(BOOL value, NSString *message) {
    if (!value) { fprintf(stderr,"FAIL: %s\n",message.UTF8String); exit(1); }
}
int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        actions = [NSMutableArray array];
        GSSettingsController *settings = [[GSSettingsController alloc] init];
        GSActivityController *activity = [[GSActivityController alloc] init];
        NSView *dashboard = [[NSClassFromString(@"GSDashboard") alloc] init];
        check(dashboard != nil,@"production menu dashboard is linked");
        NSWindow *dashboardWindow = [[NSWindow alloc] initWithContentRect:dashboard.bounds styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
        dashboardWindow.releasedWhenClosed = NO;
        dashboardWindow.contentView = dashboard;
        NSTextField *version = [dashboard valueForKey:@"version"];
        for (id value in @[@"v_d5e6eb.6b0cfffc", @"dev", @"dev-d5e6eb-dirty", [@"long<&>" stringByPaddingToLength:900 withString:@"long<&>" startingAtIndex:0], NSNull.null, @"", @"  "]) {
            [(id)dashboard update:@{@"version":value}];
            BOOL available = [value isKindOfClass:NSString.class] && [value stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet].length > 0;
            check([version.stringValue isEqualToString:available ? value : @"Version unavailable"],@"menu version preserves release/dev labels and handles null without inventing a version");
            check([version.toolTip containsString:version.stringValue],@"full version remains available in tooltip");
            check(version.alignment == NSTextAlignmentRight && version.lineBreakMode == NSLineBreakByTruncatingTail,@"menu version is a bounded right-aligned footer");
            check(NSContainsRect(dashboard.bounds,version.frame),@"long version never escapes the menu layout");
        }
        [(id)dashboard update:@{@"version":@"v_d5e6eb.6b0cfffc", @"health":@"syncing", @"title":@"Syncing"}];
        NSUInteger statusIcons = 0;
        for (NSView *view in dashboard.subviews) if ([view isKindOfClass:NSImageView.class]) statusIcons++;
        check(statusIcons == 1,@"version footer preserves the single status icon");
        check(!NSIntersectsRect(version.frame,[[dashboard valueForKey:@"detail"] frame]),@"version never covers the status summary");
        // Go's empty history serializes to JSON null before the first sample.
        NSMutableDictionary *data = [@{@"title":@"Not configured",@"canChangeFolder":@YES,@"heartbeat":@"Not yet",@"points":NSNull.null} mutableCopy];
        [settings update:data]; [activity update:data];
        check(settings.chooseFolder.enabled && settings.chooseConfig.enabled,@"empty setup exposes pickers");
        check(!settings.startStop.enabled && !settings.login.enabled,@"unconfigured service actions disabled");
        check(!settings.chooseIncoming.enabled && !settings.openIncoming.enabled,@"no incoming controls without a configuration");
        check([settings.receiveMode.stringValue containsString:@"unavailable"],@"empty configuration invents no receiving policy");
        check(![settings.security.stringValue containsString:@"Mutual TLS"],@"no invented security mode");
        check(!activity.empty.hidden && activity.table.numberOfRows == 0,@"empty activity explains setup");
        for (NSString *mode in @[@"Named LAN · TLS", @"Open LAN · TLS"]) {
            [settings update:@{@"configPath":@"/private/profile", @"security":mode, @"standalone":@YES}];
            check([settings.security.stringValue isEqualToString:mode],@"display the active LAN mode without reporting an invalid configuration");
        }
        [settings update:@{@"configPath":@"/private/profile", @"security":@"Unverified", @"standalone":@YES, @"health":@"stopped"}];
        check([settings.security.stringValue containsString:@"when the peer runs"],@"stopping a standalone peer does not invalidate the profile");
        [settings update:@{@"configPath":@"/private/config.json", @"security":@"Unverified", @"health":@"error"}];
        check([settings.security.stringValue containsString:@"needs attention"],@"an invalid configuration still warns the user");
        [data addEntriesFromDictionary:@{@"configPath":@"/private/profile.json",@"fullPath":@"/private/Workspace",@"folder":@"Workspace",@"security":@"Mutual TLS",@"title":@"Syncing",@"health":@"syncing",@"canChangeFolder":@NO,@"canStop":@YES,@"installed":@YES,@"fresh":@YES,@"login":@YES,@"canRescan":@YES,@"heartbeat":@"Nov 22, 14:00:00",@"peers":@"1 / 1",@"receive":@"1.2 MB/s",@"send":@"800 kB/s",@"peerRows":@[@{@"name":@"127.0.0.1:1234",@"state":@"Recently reachable",@"time":@"Just now",@"detail":@"Node: peer-1"}],@"transferRows":@[@{@"name":@"a<b>.bin",@"received":@"1.0 MiB",@"target":@"8.0 MiB",@"time":@"Just now",@"detail":@"Payload received this attempt, not a completion percentage."}]}];
        [settings update:data]; [activity update:data];
        data[@"receiveFolder"] = @"/private/Incoming <&>"; data[@"receiveMode"] = @"automatic";
        [settings update:data];
        check([settings.receivePath.URL.path isEqualToString:@"/private/Incoming <&>"],@"incoming folder preserves literal path");
        check([settings.receiveMode.stringValue containsString:@"no transfer approvals"],@"automatic receiving needs no confirmation");
        check(!settings.chooseIncoming.enabled && settings.openIncoming.enabled,@"running service allows open but prevents incoming folder edits");
        [settings pickIncoming:nil];
        check(settings.window.attachedSheet == nil,@"running service never opens an incoming picker");
        check(!settings.chooseFolder.enabled && !settings.chooseConfig.enabled,@"running folder cannot switch");
        check(settings.startStop.enabled && [settings.startStop.title isEqualToString:@"Stop"],@"running service exposes stop");
        check(actions.count == 0,@"snapshot updates must not invoke login or service actions");
        [settings startStop:nil];
        check([actions.lastObject isEqualToString:@"stop"],@"stop routes through existing controller");
        check(activity.table.numberOfRows == 1 && activity.empty.hidden,@"live peer rows are populated");
        [activity.table selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];
        [activity updateRowDetail];
        check([activity.rowDetail.string isEqualToString:@"Node: peer-1"],@"selected peer details readable");
        [activity.rowDetail selectAll:nil];
        [activity update:data];
        check(NSEqualRanges(activity.rowDetail.selectedRange, NSMakeRange(0,activity.rowDetail.string.length)),
              @"a live refresh leaves selected Activity text ready to copy");
        activity.tabs.selectedSegment = 1; [activity changeTab:nil];
        check(activity.table.numberOfRows == 1 && [activity.table.tableColumns[0].title isEqualToString:@"Transfer"],@"transfers tab has structured rows");
        check([activity.rowDetail.string containsString:@"verified bytes"],@"download progress explains verification");
        [activity.table selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];
        [activity updateRowDetail];
        check([activity.rowDetail.string containsString:@"not a completion percentage"],@"no misleading progress percentage");
        NSString *download = @"download:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
        NSString *session = @"session:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
        NSDictionary *job = @{@"name":@"Studio", @"id":download, @"action":download, @"detail":@"Verified download"};
        NSDictionary *transfer = @{@"name":@"Studio", @"id":session, @"action":session};
        data[@"uploads"] = @2;
        data[@"transferRows"] = @[job, transfer];
        [activity update:data];
        check([activity.footnote.stringValue containsString:@"2 sending"],@"retains upload count");
        [activity.table selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];
        [activity openTransferAtRow:0];
        check([actions.lastObject isEqualToString:download],@"open exact download");
        activity.rowDetail.selectedRange = NSMakeRange(0,8);
        data[@"transferRows"] = @[transfer, job];
        [activity update:data];
        check(activity.table.selectedRow == 1,@"selection follows ID across a reorder");
        check(NSEqualRanges(activity.rowDetail.selectedRange, NSMakeRange(0,8)),
              @"a reordered transfer keeps its selected substring");
        data[@"transferRows"] = @[transfer, @{@"name":@"Studio", @"id":download, @"action":download, @"detail":@"Complete"}];
        [activity update:data];
        check([activity.rowDetail.string isEqualToString:@"Complete"],@"a new transfer status replaces stale detail");
        [activity openTransferAtRow:0];
        check([actions.lastObject isEqualToString:session],@"open exact folder session");
        data[@"fresh"] = @NO; data[@"canStop"] = @NO; data[@"canStart"] = @YES; data[@"canRescan"] = @NO; data[@"canChangeFolder"] = @YES;
        [activity update:data]; [settings update:data];
        [activity openTransferAtRow:1];
        check([actions.lastObject isEqualToString:session],@"historical rows cannot activate a job");
        check([activity.freshness.stringValue hasPrefix:@"Historical"],@"stale snapshot explicitly historical");
        check(!activity.rescan.enabled && settings.chooseFolder.enabled,@"stopped state gating");
        check(settings.chooseIncoming.enabled,@"stopped service enables incoming picker");
        [settings.openIncoming performClick:nil];
        check([actions.lastObject isEqualToString:@"incoming-folder"],@"opening incoming folder routes through controller");
        NSArray<NSString *> *expectedActions = @[@"stop", download, session, @"incoming-folder"];
        check([actions isEqualToArray:expectedActions],@"only the four requested actions reached the controller");
        for (NSString *mode in @[@"manual",@"off"]) {
            data[@"receiveMode"] = mode; [settings update:data];
            NSString *expected = [mode isEqualToString:@"manual"] ? @"approval required" : @"Receiving off";
            check([settings.receiveMode.stringValue containsString:expected],@"explicit receiving policy remains honest");
        }
        data[@"receiveFolder"] = NSNull.null; data[@"receiveMode"] = NSNull.null; [settings update:data];
        check(!settings.chooseIncoming.enabled && !settings.openIncoming.enabled,@"null receiving snapshot disables actions");
        data[@"receiveFolder"] = @"/private/Incoming <&>"; data[@"receiveMode"] = @"automatic"; [settings update:data];
        check([settings.window.contentView isKindOfClass:NSScrollView.class],@"settings remains accessible on smaller displays");
        for (NSAppearanceName name in @[NSAppearanceNameAqua,NSAppearanceNameDarkAqua]) {
            for (NSWindow *window in @[settings.window,activity.window,dashboardWindow]) {
                window.appearance = [NSAppearance appearanceNamed:name];
                [window.contentView layoutSubtreeIfNeeded];
                NSBitmapImageRep *bitmap = [window.contentView bitmapImageRepForCachingDisplayInRect:window.contentView.bounds];
                [window.contentView cacheDisplayInRect:window.contentView.bounds toBitmapImageRep:bitmap];
                check(bitmap.pixelsWide > 0 && bitmap.pixelsHigh > 0,@"native window renders in both appearances");
                check([[window.effectiveAppearance bestMatchFromAppearancesWithNames:@[NSAppearanceNameAqua,NSAppearanceNameDarkAqua]] isEqualToString:name],@"window follows requested appearance");
            }
        }
        check([actions isEqualToArray:expectedActions],@"rendering windows dispatches no actions");
        NSString *peerID = @"cccccccccccccccccccccccccccccccc";
        NSString *peer = [@"peer-settings:" stringByAppendingString:peerID];
        NSDictionary *online = @{@"name":@"Studio", @"id":peerID, @"action":peer};
        NSDictionary *offline = @{@"name":@"Studio", @"id":@"dddddddddddddddddddddddddddddddd"};
        data[@"peerRows"] = @[online,offline];
        data[@"canManagePeer"] = @YES;
        activity.tabs.selectedSegment = 0; [activity changeTab:nil];
        [activity update:data];
        [activity openTransferAtRow:0];
        check([actions isEqualToArray:expectedActions],@"historical peer must not open settings");
        data[@"fresh"] = @YES;
        [activity update:data];
        check([activity.footnote.stringValue containsString:@"YOLO"],@"live peer explains the settings shortcut");
        [activity openTransferAtRow:1];
        [activity openTransferAtRow:0];
        check([actions isEqualToArray:[expectedActions arrayByAddingObject:peer]],@"only the exact live peer opens settings");
        NSArray<NSString *> *beforeClose = [actions copy];
        [settings.window close]; [activity.window close]; [dashboardWindow close];
        check([actions isEqualToArray:beforeClose],@"closing windows dispatches no actions");
        puts("AppKit passed version, status icon, live and historical tables, receiving, YOLO peer settings, light/dark rendering and window closure.");
    }
    return 0;
}
