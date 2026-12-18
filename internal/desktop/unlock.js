// Это системный диалог osascript. Код не исполняется в браузере.
ObjC.import('Foundation')

function run(argv) {
    const t = JSON.parse(argv[0])
    const app = Application.currentApplication()
    app.includeStandardAdditions = true
    let result = 'E'
    try {
        const response = app.displayDialog(t.unlock, {
            withTitle: t.title + ' · ' + t.signer,
            defaultAnswer: '',
            hiddenAnswer: true,
            buttons: [t.cancel, t.start],
            defaultButton: t.start,
            cancelButton: t.cancel
        })
        const pass = response.textReturned
        if (response.buttonReturned === t.cancel) result = 'C'
        else if (response.buttonReturned === t.start && typeof pass === 'string' &&
                 pass.trim() && Array.from(pass).length <= 128 && !/[\x00-\x1f\x7f]/.test(pass)) {
            result = 'K' + pass + '\n'
        }
    } catch (e) {
        if (e && (Number(e.errorNumber) === -128 || Number(e.number) === -128)) result = 'C'
    }
    const bytes = $(result).dataUsingEncoding($.NSUTF8StringEncoding)
    $.NSFileHandle.fileHandleWithStandardOutput.writeData(bytes)
}
