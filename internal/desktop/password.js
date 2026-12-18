// Выполняется только системным osascript. В окне WebKit этот код не загружается.
ObjC.import('Foundation')

function run(argv) {
    // The app always supplies the copy. The stand-alone protocol test uses run().
    const t = argv && argv.length ? JSON.parse(argv[0]) : {
        title: 'Tezos Baker', cancel: 'Отмена', next: 'Продолжить', create: 'Создать ключ',
        first: 'Новый пароль', second: 'Повторите пароль', instructions: 'От 12 до 128 символов.',
        again: 'Введите тот же пароль.', length: 'Нужно от 12 до 128 символов.',
        mismatch: 'Пароли не совпадают.'
    }
    const app = Application.currentApplication()
    app.includeStandardAdditions = true

    function prompt(text, button) {
        const response = app.displayDialog(text, {
            withTitle: t.title,
            defaultAnswer: '',
            hiddenAnswer: true,
            buttons: [t.cancel, button],
            defaultButton: button,
            cancelButton: t.cancel
        })
        if (response.buttonReturned === t.cancel) return null
        if (response.buttonReturned !== button || typeof response.textReturned !== 'string') {
            throw new Error('dialog')
        }
        return response.textReturned
    }

    // Не используем числовые коды NSAlert. Только явная отмена даёт C.
    function collect() {
        let notice = ''
        while (true) {
            const pass = prompt(notice + t.first + ' · 1/2\n\n' + t.instructions, t.next)
            if (pass === null) return 'C'
            const n = Array.from(pass).length
            if (n < 12 || n > 128 || !pass.trim() || /[\x00-\x1f\x7f]/.test(pass)) {
                notice = t.length + '\n\n'
                continue
            }
            const repeat = prompt(t.second + ' · 2/2\n\n' + t.again, t.create)
            if (repeat === null) return 'C'
            if (pass === repeat) return 'K' + pass + '\n' + pass + '\n'
            notice = t.mismatch + '\n\n'
        }
    }

    let result
    try {
        result = collect()
    } catch (e) {
        // Отмена стандартного диалога (кнопка или Escape) возвращает -128.
        result = e && (Number(e.errorNumber) === -128 || Number(e.number) === -128) ? 'C' : 'E'
    }
    // Не возвращаем ответ интерпретатору. stdout подключён к каналу Octez.
    const bytes = $(result).dataUsingEncoding($.NSUTF8StringEncoding)
    $.NSFileHandle.fileHandleWithStandardOutput.writeData(bytes)
}
