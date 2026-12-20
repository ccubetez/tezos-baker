"""Offline wallet UI. Intercept every URL and emulate Temple, including Mainnet."""
import os
import runpy
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

mock = runpy.run_path(str(Path(__file__).with_name('wallet-smoke.py')))
ADDR = mock['ADDR']
BLOCK = mock['BIND']
PROPOSAL = 'PsDsoic2z535nuvf9UKazMU2kVbvSvFwWF8ZpezHJHgR9BdCwZD'
OP = mock['HASHES']['bind']
ID = 'A' * 26


class VoteFixture(mock['Fixture']):
    def __init__(self, lang, choice, main, mode):
        super().__init__('bind')
        self.main = main
        self.mode = mode
        self.draft = dict(
            Period=189, Proposal=PROPOSAL, Choice=choice,
            Phase={'support': 'proposal', 'nay': 'promotion'}.get(choice, 'exploration'))
        prefix = BLOCK['Payload'][:66]
        body = '00' + '03' * 20 + '000000bd'
        if choice == 'support':
            self.payload = prefix + '05' + body + '00000020' + '42' * 32
        else:
            self.payload = prefix + '06' + body + '42' * 32 + {'yay': '00', 'nay': '01', 'pass': '02'}[choice]
        self.state.update(
            Intent='governance', Language=lang, Info={}, KeyAddress='', PublicKey='',
            RPC=mock['MAIN_RPC' if main else 'RPC'], Chain=mock['MAIN_CHAIN' if main else 'CHAIN'],
            Vote=dict(self.draft, Status='draft', ID='', Hash='', Branch='', Level=0, Payload=''))

    def api(self, d):
        s = self.state
        vote = s['Vote']
        cmd = d['Cmd']
        self.commands.append(cmd)
        if cmd == 'info':
            assert d == dict(Cmd=cmd)
        elif cmd in ('connected', 'disconnect'):
            assert d == dict(Cmd=cmd, Manager=ADDR)
            s.update(Connected=cmd == 'connected')
        elif cmd == 'prepareVote':
            assert s['Connected'] and not s['Busy'] and vote['Status'] == 'draft'
            assert d == dict(Cmd=cmd, Manager=ADDR, Vote=self.draft, MainnetConfirmed=self.main)
            s.update(Busy=True)
            vote.update(Status='review', ID=ID, Branch=BLOCK['Branch'], Level=BLOCK['Level'])
            response = dict(s, Vote=dict(vote, Payload=self.payload))
            if self.mode == 'tampered':
                response['Vote']['Payload'] = self.payload.replace('bd42', 'bd43')
            if self.mode == 'period':
                response['Vote']['Period'] += 1
            return response
        elif cmd == 'injectVote':
            assert s['Busy'] and self.mode in ('submitted', 'unknown')
            assert d == dict(Cmd=cmd, Manager=ADDR, ID=ID, Signature=mock['SIGNATURE'])
            vote.update(Status=self.mode, Hash=OP)
            s.update(Busy=False)
        elif cmd == 'cancelVote':
            assert s['Busy'] and self.mode in ('refused', 'tampered', 'switched')
            assert d == dict(Cmd=cmd, Manager=ADDR, ID=ID)
            vote.update(Status='draft', ID='', Branch='', Level=0)
            s.update(Busy=False)
        else:
            raise AssertionError(d)
        return s


def run(browser, lang, choice, main=False, mode='submitted'):
    f = VoteFixture(lang, choice, main, mode)
    p = browser.new_page(
        viewport=dict(width=390 if main else 1120, height=920),
        service_workers='block', color_scheme='dark' if main else 'light')
    p.set_default_timeout(4000)
    p.on('pageerror', lambda error: f.errors.append(str(error)))
    p.route('**/*', f.route)
    emulation = mode if mode in ('refused', 'switched') else 'bind'
    p.add_init_script(script=mock['emulator'](emulation, f.state['RPC']))
    tid = p.get_by_test_id
    try:
        p.goto(mock['ORIGIN'] + '/#' + mock['TOKEN'])
        expect(tid('vote-review')).to_contain_text(PROPOSAL)
        expect(tid('vote-review')).to_contain_text('189')
        expect(tid('vote-confirm')).to_be_disabled()
        expect(tid('send')).to_be_disabled()
        expect(tid('mainnet-confirm')).to_have_count(int(main))
        expect(tid('mainnet-warning')).to_have_count(int(main))
        assert not p.evaluate('document.documentElement.scrollWidth > innerWidth+1')
        tid('connect').click()
        tid('vote-confirm').check()
        if main:
            expect(tid('send')).to_be_disabled()
            tid('mainnet-confirm').check()
        expect(tid('send')).to_be_enabled()
        assert 'prepareVote' not in f.commands
        tid('send').click()
        if mode in ('submitted', 'unknown'):
            expect(tid('vote-result')).to_contain_text(OP)
            assert f.commands.count('injectVote') == 1
            assert 'cancelVote' not in f.commands
        else:
            expect(p.get_by_role('alert')).to_be_visible()
            assert 'injectVote' not in f.commands
            if mode != 'period':
                assert f.commands.count('cancelVote') == 1
        expect(tid('send')).to_have_count(0)
        tid('refresh').click()
        expect(tid('refresh')).to_be_enabled()
        expect(tid('send')).to_have_count(0)
        assert f.commands.count('prepareVote') == 1
        requests = p.evaluate('window.__templeCalls.filter(x => x.type && ["SIGN_REQUEST", "OPERATION_REQUEST"].includes(x.type))')
        if mode in ('tampered', 'period', 'switched'):
            assert requests == []
        else:
            assert requests == [dict(type='SIGN_REQUEST', sourcePkh=ADDR, payload=f.payload)]
        assert not f.errors, f.errors
        print('PASS vote', lang, choice, main, mode, flush=True)
    finally:
        p.close()
        if f.errors:
            raise AssertionError(f.errors)


if __name__ == '__main__':
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.environ.get('CHROMIUM_BIN'), headless=True)
        try:
            run(browser, 'en', 'support')
            run(browser, 'ru', 'yay', True)
            run(browser, 'fr', 'nay', True)
            run(browser, 'es', 'pass', True)
            run(browser, 'ja', 'support', True)
            for case in ('unknown', 'refused', 'tampered', 'switched', 'period'):
                run(browser, 'en', 'yay', mode=case)
        finally:
            browser.close()
