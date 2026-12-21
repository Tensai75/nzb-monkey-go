#import <AppKit/AppKit.h>

@interface NZBMonkeyAppDelegate : NSObject <NSApplicationDelegate>
@property(nonatomic, strong) NSMutableArray<NSTask *> *activeTasks;
@property(nonatomic) BOOL receivedURL;
@end

@implementation NZBMonkeyAppDelegate

- (instancetype)init {
    self = [super init];
    if (self) {
        _activeTasks = [NSMutableArray array];
    }
    return self;
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    (void)notification;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(NSEC_PER_SEC)),
                   dispatch_get_main_queue(), ^{
        if (!self.receivedURL && self.activeTasks.count == 0) {
            [self showAlert:@"NZB Monkey Go handles nzblnk links."
            informativeText:@"Open an nzblnk:// link in your browser to download its NZB file."];
            [NSApp terminate:nil];
        }
    });
}

- (void)application:(NSApplication *)application openURLs:(NSArray<NSURL *> *)urls {
    (void)application;
    for (NSURL *url in urls) {
        if ([[url.scheme lowercaseString] isEqualToString:@"nzblnk"]) {
            self.receivedURL = YES;
            [self runCLIWithURL:url.absoluteString];
        }
    }
}

- (void)runCLIWithURL:(NSString *)url {
    NSURL *cliURL = [[NSBundle.mainBundle.bundleURL
        URLByAppendingPathComponent:@"Contents"]
        URLByAppendingPathComponent:@"MacOS/nzb-monkey-go"];
    NSTask *task = [[NSTask alloc] init];
    task.launchPath = cliURL.path;
    task.arguments = @[ url ];
    task.currentDirectoryPath = cliURL.URLByDeletingLastPathComponent.path;

    NSPipe *outputPipe = [NSPipe pipe];
    NSMutableData *outputData = [NSMutableData data];
    NSFileHandle *readHandle = outputPipe.fileHandleForReading;
    __block BOOL taskFinished = NO;
    __block BOOL pipeFinished = NO;
    __block NSInteger terminationStatus = 0;
    __block BOOL finishStarted = NO;

    __weak NSTask *weakTask = task;
    __weak typeof(self) weakSelf = self;
    void (^finishIfReady)(void) = ^{
        NSData *capturedOutput = nil;
        NSInteger status = 0;
        @synchronized (outputData) {
            if (!taskFinished || !pipeFinished || finishStarted) {
                return;
            }
            finishStarted = YES;
            capturedOutput = [outputData copy];
            status = terminationStatus;
        }

        dispatch_async(dispatch_get_main_queue(), ^{
            typeof(self) strongSelf = weakSelf;
            if (strongSelf == nil) {
                return;
            }
            NSTask *strongTask = weakTask;
            if (strongTask != nil) {
                [strongSelf.activeTasks removeObjectIdenticalTo:strongTask];
            }
            if (status != 0) {
                [strongSelf showAlert:@"NZB Monkey Go could not process the link."
                      informativeText:[NSString stringWithFormat:@"%@\n\nEnable debug = true in config.txt for more details.",
                                                                      [strongSelf lastErrorLineFromOutput:capturedOutput]]];
            }
            if (strongSelf.activeTasks.count == 0) {
                [NSApp terminate:nil];
            }
        });
    };

    readHandle.readabilityHandler = ^(NSFileHandle *handle) {
        NSData *data = handle.availableData;
        @synchronized (outputData) {
            if (data.length > 0) {
                [outputData appendData:data];
            } else {
                pipeFinished = YES;
                handle.readabilityHandler = nil;
            }
        }
        finishIfReady();
    };
    task.standardOutput = outputPipe;
    task.standardError = outputPipe;

    @try {
        [self.activeTasks addObject:task];
        task.terminationHandler = ^(NSTask *finishedTask) {
            @synchronized (outputData) {
                taskFinished = YES;
                terminationStatus = finishedTask.terminationStatus;
            }
            finishIfReady();
        };
        [task launch];
    } @catch (NSException *exception) {
        [self.activeTasks removeObjectIdenticalTo:task];
        [self showAlert:@"NZB Monkey Go could not start."
        informativeText:exception.reason ?: @"Unknown error"];
        [NSApp terminate:nil];
    }
}

- (NSString *)lastErrorLineFromOutput:(NSData *)output {
    NSString *text = [[NSString alloc] initWithData:output encoding:NSUTF8StringEncoding];
    if (text == nil) {
        text = [[NSString alloc] initWithData:output encoding:NSISOLatin1StringEncoding];
    }
    NSArray<NSString *> *lines = [text componentsSeparatedByCharactersInSet:NSCharacterSet.newlineCharacterSet];
    NSCharacterSet *whitespace = NSCharacterSet.whitespaceAndNewlineCharacterSet;
    NSString *lastLine = nil;
    NSString *lastErrorLine = nil;
    for (NSString *line in lines) {
        NSString *trimmedLine = [line stringByTrimmingCharactersInSet:whitespace];
        if (trimmedLine.length == 0) {
            continue;
        }
        lastLine = trimmedLine;
        if ([trimmedLine localizedCaseInsensitiveContainsString:@"ERROR:"]) {
            lastErrorLine = trimmedLine;
        }
    }
    return lastErrorLine ?: lastLine ?: @"No error details were reported.";
}

- (void)showAlert:(NSString *)message informativeText:(NSString *)informativeText {
    [NSApp activateIgnoringOtherApps:YES];
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = message;
    alert.informativeText = informativeText;
    alert.alertStyle = NSAlertStyleWarning;
    [alert runModal];
}

@end

int main(int argc, const char *argv[]) {
    (void)argc;
    (void)argv;
    @autoreleasepool {
        NSApplication *application = NSApplication.sharedApplication;
        NZBMonkeyAppDelegate *delegate = [[NZBMonkeyAppDelegate alloc] init];
        [application setActivationPolicy:NSApplicationActivationPolicyAccessory];
        application.delegate = delegate;
        [application run];
    }
    return 0;
}
