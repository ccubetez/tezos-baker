// Использует системные Cocoa и WebKit через JavaScript for Automation.
ObjC.import('Cocoa')
ObjC.import('WebKit')

function run(argv) {
    const menuText = JSON.parse(argv[0])
    const input = $.NSFileHandle.fileHandleWithStandardInput
    const output = $.NSFileHandle.fileHandleWithStandardOutput
    const address = ObjC.unwrap($.NSString.alloc.initWithDataEncoding(input.availableData, $.NSUTF8StringEncoding)).trim()
    const app = $.NSApplication.sharedApplication
    app.setActivationPolicy(0)
    const frame = $.NSMakeRect(0, 0, 1180, 800)
    // Titled, closable, miniaturizable, resizable.
    const win = $.NSWindow.alloc.initWithContentRectStyleMaskBackingDefer(frame, 15, 2, false)
    win.releasedWhenClosed = false
    win.title = 'Tezos Baker · ' + argv[2]
    win.center
    const config = $.WKWebViewConfiguration.alloc.init
    config.websiteDataStore = $.WKWebsiteDataStore.nonPersistentDataStore
    const view = $.WKWebView.alloc.initWithFrameConfiguration(frame, config)
    view.autoresizingMask = 18
    win.contentView = view
    function present() {
        win.deminiaturize(null)
        win.makeKeyAndOrderFront(null)
        app.activateIgnoringOtherApps(true)
    }

    let buffer = ''
    ObjC.registerSubclass({
        name: 'TezosBakerViewController',
        superclass: 'NSObject',
        methods: {
            'reopen:': {
                types: ['void', ['id']],
                implementation: function () { present() }
            },
            'onCommand:': {
                types: ['void', ['id']],
                implementation: function () {
                    const data = input.availableData
                    if (data.length === 0) {
                        app.terminate(null)
                        return
                    }
                    buffer += ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding))
                    const messages = buffer.split('\n')
                    buffer = messages.pop()
                    messages.forEach(function (message) {
                        if (message === 'show') present()
                        if (/^lang [0-4]$/.test(message)) updateMenu(Number(message.slice(5)))
                    })
                    input.waitForDataInBackgroundAndNotify
                }
            }
        }
    })
    const actions = $.TezosBakerViewController.alloc.init
    $.NSNotificationCenter.defaultCenter.addObserverSelectorNameObject(
        actions, 'onCommand:', $.NSFileHandleDataAvailableNotification, input)
    input.waitForDataInBackgroundAndNotify
    const status = $.NSStatusBar.systemStatusBar.statusItemWithLength(-1)
    status.button.title = 'Tezos'
    status.button.target = actions
    status.button.action = 'reopen:'

    function updateMenu(lang) {
        const bar = $.NSMenu.alloc.initWithTitle('Tezos Baker')
        function text(key) { return menuText[key][lang] }
        function submenu(title, items) {
            const parent = $.NSMenuItem.alloc.initWithTitleActionKeyEquivalent(title, null, '')
            const menu = $.NSMenu.alloc.initWithTitle(title)
            parent.submenu = menu
            bar.addItem(parent)
            items.forEach(function (item) {
                menu.addItemWithTitleActionKeyEquivalent(text(item[0]),item[1],item[2])
            })
        }
        status.button.toolTip = text('show') + ' · ' + argv[2]
        submenu('Tezos Baker', [['hide','hide:','h'], ['close','performClose:','w']])
        submenu(text('edit'), [['undo','undo:','z'],['cut','cut:','x'],
            ['copy','copy:','c'],['paste','paste:','v'],['selectAll','selectAll:','a']])
        app.mainMenu = bar
    }
    updateMenu(Number(argv[1]))
    view.loadRequest($.NSURLRequest.requestWithURL($.NSURL.URLWithString(address)))
    present()
    output.writeData($('ready\n').dataUsingEncoding($.NSUTF8StringEncoding))
    app.run
}
