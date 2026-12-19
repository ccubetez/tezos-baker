"""Offline Chrome wallet smoke. Run python3 scripts/wallet-smoke.py [case ...]. No real wallet or network."""
import os
import tempfile
import hashlib
import json
from pathlib import Path
import re
import sys
import time
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect

DIST = Path(os.environ.get('WALLET_DIST',Path(__file__).resolve().parents[1] / 'ui' / 'dist'))

ORIGIN = 'http://127.0.0.1:49191'
TOKEN = hashlib.sha256(b'local-ui-fixture').hexdigest()
ADDR = 'tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY'
PUB = 'edpktfYsKU8VnfSYBFmLa99mxsLtjwZsmv52KsQn4tscpyYxJWA91m'
KEY = 'tz1PNv89mrNEwFfiUC2kfBNPqw3UmsgstcEX'
# Fixed synthetic branch, manager and consensus key. Never sign real bytes.
BIND = dict(Payload='03c00bd8326e5360e90c9def401811c604605523afd4ecfa057d104538381d36cd'
                    + '7200' + '03'*20 + 'd00f7c98750000' + '03'*32 + '00',
            Branch='BMAru942aF3wWfbeLLWJ4DqLKXJh3JsjQ6WShU1PsoXTKPiUQcn',
            Counter='124', Gas='15000', Fee='2000', Level=6360439)
# 64 dummy bytes with a valid Base58Check envelope.
SIGNATURE = 'edsigtYj61UZryL5fhmj8GuPjkzXCi5xEieuNS3SKKQ2YSD3KxnJY1WK3jbVdKmNCnBb2HsUwsThyWvCw6ftBVfWdjLdPhgiQv6'
HASHES = {'bind':'onfYCj5ukLdadXBt5YHPrRsfN8doR2W72Vx7QirMB5AAX1uUFxy',
          'stake':'onfyr4vgnoo4RxAebKDty1qXMRwuigsgCuyigviKLAmRPaWRwdQ'}
HASHES['policy'] = HASHES['payout'] = HASHES['stake']
PAYOUT = dict(ID=hashlib.sha256(b'synthetic-batch-1').hexdigest(),Cycle=482,FeeBPS=525,Total="7000001",
              Lines=[dict(Address="tz28gUB7pmGR8cVBTBMnDhQma18mWDbp6nyQ", Amount="1"),
                     dict(Address="tz49NV6fKCpKSzaM9cUstHqPvwHHnw99bura", Amount="7000000")])
POLICY = dict(Limit=2500001, Edge=35000001, PreviousLimit=0, PreviousEdge=1000000000,
              MaxLimit=9000000, Delay=5)
RPC = 'https://rpc.shadownet.teztnets.com'
CHAIN = 'NetXsqzbfFenSTS'
MAIN_RPC = 'https://rpc.tzkt.io/mainnet'
MAIN_CHAIN = 'NetXdQprcVkpaWU'
CASES = ('bind','stake','wrong','refused','switched','rpc','tampered','guided','session','policy','payout')

def emulator(case,rpc=RPC):
    config = dict(mode=case,addr=ADDR,pub=PUB,key=KEY,rpc=rpc,stakeHash=HASHES['stake'],signature=SIGNATURE)
    return '''(() => {
    const {mode,addr,pub,key,rpc,stakeHash,signature} = '''+json.dumps(config)+''';
    const calls = window.__templeCalls = [];
    addEventListener("message", ev => {
      if (ev.source !== window || ev.origin !== location.origin ||
          ev.data?.type !== "TEMPLE_PAGE_REQUEST") return;
      const {reqId, payload:cmd} = ev.data;
      calls.push(cmd);
      const send = (payload, error=false, delay=1) => setTimeout(() => postMessage({
        type: error ? "TEMPLE_PAGE_ERROR_RESPONSE" : "TEMPLE_PAGE_RESPONSE",
        reqId, payload
      }, location.origin), delay);
      if (cmd === "PING") return send("PONG");
      const permission = {
         pkh: mode === "wrong" || (mode === "switched" && cmd.type === "GET_CURRENT_PERMISSION_REQUEST") ? key : addr,
         rpc: mode === "rpc" ? "https://rpc.tzkt.io/mainnet" : rpc,
         publicKey: pub
      };
      if (cmd.type === "PERMISSION_REQUEST") return send({type:"PERMISSION_RESPONSE", ...permission});
      if (cmd.type === "GET_CURRENT_PERMISSION_REQUEST")
        return send({type:"GET_CURRENT_PERMISSION_RESPONSE", permission});
      if (cmd.type === "SIGN_REQUEST") {
        if (mode === "refused") return send("NOT_GRANTED",true,145);
        if (mode === "bind") return send({type:"SIGN_RESPONSE", signature},false,145);
      }
      if (cmd.type === "OPERATION_REQUEST" && mode === "refused-payout")
        return send("NOT_GRANTED",true,145);
      if (cmd.type === "OPERATION_REQUEST" && ["unknown-policy","unknown-payout"].includes(mode))
        return send({type:"OPERATION_RESPONSE", opHash:"invalid"},false,145);
      if (cmd.type === "OPERATION_REQUEST" && ["stake","policy","payout"].includes(mode))
        return send({type:"OPERATION_RESPONSE", opHash:stakeHash},false,145);
      throw Error("Unexpected request: " + cmd.type);
    });
    })();'''

class Fixture:
    def __init__(self, case):
        self.case = case
        self.commands = []
        self.errors = []
        self.switch_response = False
        self.kind = case if case in ('stake','policy','payout') else 'bind'
        self.info = dict(Level=BIND['Level'], Cycle=483, Delay=2, PendingCycle=0,
                         Active=KEY if self.kind=='stake' else ADDR, Pending='', Balance='9329999216',
                         Staked='0', MinPower='6000000000', MinStake='600000000')
        self.state = dict(Connected=False, Busy=False, Address=ADDR, Message='Подключите Temple.',
                          Pending='', Cycle=483, PendingCycle=0, Chain=CHAIN, KeyAddress=KEY,
                          PublicKey=PUB, Attempt=None, CanReset=False)
        if self.kind=='policy':
            self.state.update(Policy=POLICY.copy(),Intent='policy',KeyAddress='',PublicKey='')
        if self.kind=='payout':
            self.state.update(Payout=PAYOUT.copy(),Intent='payout',RPC=RPC,KeyAddress='',PublicKey='')
    def api(self, d):
        s,w = self.state,self.info
        cmd = d['Cmd']
        self.commands.append(cmd)
        if s.get('Intent')=='connect':
            assert cmd in ('info','disconnect','connected'),cmd
        if cmd != 'injectBind': assert 'Signature' not in d, cmd
        if cmd != 'info': assert d.get('Manager') == ADDR, d
        a = s['Attempt']
        if cmd == 'connected':
            assert self.case not in ('wrong','rpc'), d
            s.update(Address=d['Manager'], Connected=True, Message='Temple подключён к делегату Shadownet.')
        elif cmd == 'disconnect':
            s.update(Connected=False, Message='Сеанс Temple отключён.')
        elif self.kind=='payout' and cmd=='prepare':
            assert s['Connected'] and not s['Busy'] and not a and not s.get('PayoutReadOnly'), d
            expected=dict(Cmd='prepare',Kind='payout',ID=PAYOUT['ID'],Manager=ADDR,
                          Active=w['Active'],Balance=w['Balance'],Staked=w['Staked'],Cycle=w['Cycle'])
            if s['Chain']==MAIN_CHAIN: expected.update(MainnetConfirmed=True)
            assert d==expected,d
            s.update(Busy=True)
        elif self.kind=='payout' and cmd in ('submitted','unknown','rejected'):
            assert s['Busy'] and not a,d
            expected=dict(Cmd=cmd,Manager=ADDR,ID=PAYOUT['ID'])
            if cmd=='submitted': expected.update(Hash=HASHES['payout'])
            assert d==expected,d
            s.update(Busy=False,PayoutReadOnly=True)
        elif cmd == 'prepare':
            assert s['Connected'] and not s['Busy'] and not a, d
            assert d['Kind'] == self.kind and d['KeyAddress']==s['KeyAddress'], d
            assert d.get('MainnetConfirmed',False) == (s['Chain']==MAIN_CHAIN),d
            for k in ('Active','Balance','Cycle','Staked'): assert d.get(k)==w[k], (k,d,w)
            amount = d.get('Amount','')
            assert amount == ('6000000000' if self.kind=='stake' else ''), d
            s.update(Busy=True, Message='Проверьте параметры в Temple.',
                     Attempt=dict(ID='a'*26,Kind=d['Kind'],Amount=amount,Before=w['Staked'],
                                  KeyAddress=s['KeyAddress'], Hash='',Status='review',Level=w['Level'],Created=int(time.time())))
            if self.kind=='policy':
                assert 'Amount' not in d and d.get('Policy')==POLICY, d
                s['Attempt']['Policy'] = d['Policy'].copy()
            else:
                assert 'Policy' not in d
        elif cmd in ('injectBind','submitted','unknown','rejected'):
            assert a and d['ID']==a['ID'] and a['Status']=='review', d
            s['Busy']=False
            if self.kind=='policy' and cmd in ('unknown','submitted'):
                s['PolicyReadOnly']=True
            if cmd == 'injectBind':
                assert self.case=='bind',d
                assert d==dict(Cmd='injectBind',Manager=ADDR,ID=a['ID'],Signature=SIGNATURE),d
                a.update(Hash=HASHES['bind'], Status='submitted')
                s['Message']='Локальный узел вернул хеш. Ждём обновления делегата в Shadownet.'
            elif cmd == 'submitted':
                assert self.kind in ('stake','policy'),d
                assert d['Hash']==HASHES[self.kind],d
                a.update(Hash=d['Hash'], Status='submitted')
                s['Message']='Temple вернул хеш. Ждём обновления делегата в Shadownet.'
            elif cmd=='unknown':
                a['Status']='unknown'
                s['Message']='Результат не подтверждён. Проверьте историю Temple до повторной попытки.'
            else:
                s.update(Attempt=None, Message='Запрос отклонён в Temple.')
        elif cmd=='reset':
            assert s['CanReset'] and d['ID']==a['ID'], d
            s.update(Attempt=None,CanReset=False,PolicyReadOnly=True)
        elif cmd=='info':
            if a and a['Status']=='submitted' and w['Level']>a['Level']:
                s.update(Attempt=None, Message='Локальный узел подтвердил изменение состояния делегата.')
        else:
            raise AssertionError(d)
        s.update(Pending=w['Pending'],PendingCycle=w['PendingCycle'])
        # Real WalletCall returns a zero WalletInfo on the immediate result response.
        view = w if cmd not in ('injectBind','submitted','unknown','rejected','disconnect') else {k:type(v)() for k,v in w.items()}
        response = dict(s,Info={} if s.get('Intent')=='connect' else view)
        if cmd=='prepare' and self.switch_response:
            if self.switch_response=='payout':
                response['Payout']=dict(PAYOUT,Lines=PAYOUT['Lines'][::-1])
            elif self.switch_response=='total':
                response['Payout']=dict(PAYOUT,Total='7000002')
            elif self.switch_response=='draft':
                response['Policy']=dict(POLICY,Edge=POLICY['Edge']+1)
            elif self.switch_response=='attempt':
                response['Attempt']=dict(s['Attempt'],Policy=dict(POLICY,Limit=1))
            else:
                response.update(Chain=CHAIN,RPC=RPC)
        if cmd=='prepare' and self.kind=='bind':
            response['Bind'] = BIND.copy()
            if self.case=='tampered':
                # Last byte of the public key changed, same layout and length.
                response['Bind']['Payload'] = BIND['Payload'][:-4] + '0400'
        return response
    def route(self,route):
        req=route.request
        try:
            path=urlsplit(req.url).path
            assert req.url.startswith(ORIGIN+'/') and TOKEN not in req.url, req.url
            if path=='/api':
                assert req.method=='POST' and req.headers.get('authorization')=='Bearer '+TOKEN, 'unexpected API headers or method'
                assert req.headers.get('origin')==ORIGIN and req.headers.get('content-type')=='application/json'
                assert len(req.post_data_buffer)<=1024
                return route.fulfill(json=self.api(req.post_data_json))
            if path=='/favicon.ico': return route.fulfill(status=204)
            assert path in ('/','/wallet.js','/wallet.css','/logo.svg'),path
            return route.fulfill(path=DIST/(path[1:] or 'wallet.html'), headers={
                'content-security-policy': "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'",
                'x-content-type-options':'nosniff', 'cache-control':'no-store'
            })
        except Exception as exc:
            self.errors.append(repr(exc))
            route.fulfill(status=409,json={'error':'Ошибка тестового запроса'})
    def advance(self):
        w=self.info
        w['Level']+=2
        if self.kind=='bind':
            w.update(Pending=KEY, PendingCycle=486, Balance=str(int(w['Balance']) - int(BIND['Fee'])))
        elif self.kind=='stake':
            w.update(Staked='6000000000', Balance='3329998888')
        else:
            w.update(Balance=str(int(w['Balance'])-470))

def run(browser,case):
    fixture=Fixture(case)
    p=browser.new_page(viewport={'width':395 if case in ('wrong','refused') else 1100,'height':880},
                       locale='ru-RU',service_workers='block',color_scheme='dark' if case in ('stake','switched','refused') else 'light')
    p.set_default_timeout(4500)
    p.on('pageerror',lambda err: fixture.errors.append(str(err)))
    p.route('**/*',fixture.route)
    p.add_init_script(script=emulator(case))
    tid=p.get_by_test_id
    def calls():
        return p.evaluate('window.__templeCalls')
    def typed(name):
        return [v for v in calls() if isinstance(v,dict) and v['type']==name+'_REQUEST']
    def no_dispatch():
        assert not typed('SIGN') and not typed('OPERATION') and 'injectBind' not in fixture.commands
    def wait_cmd(cmd,n=1):
        deadline=time.monotonic()+5
        while fixture.commands.count(cmd)<n and time.monotonic()<deadline and not fixture.errors:
            p.wait_for_timeout(30)
        assert not fixture.errors,fixture.errors
        assert fixture.commands.count(cmd)>=n,(cmd,fixture.commands)
        p.wait_for_timeout(100)
    def snap(name):
        p.screenshot(path=OUT/('wallet18-'+name+'.png'),full_page=True)
        assert p.locator('input[type=password]').count()==0
        assert p.evaluate('document.documentElement.scrollWidth <= innerWidth+1'), 'horizontal overflow'
    def blocked(name):
        b=tid(name)
        return b.count()==0 or not b.is_visible() or b.is_disabled()
    def flow():
        p.goto(ORIGIN+'/#'+TOKEN)
        wait_cmd('info')
        expect(tid('connect')).to_be_enabled()
        assert not typed('PERMISSION') and not fixture.state['Connected']
        no_dispatch()
        assert TOKEN not in p.url,'fragment not erased'
        if case=='bind': snap('initial')
        tid('connect').click()
        deadline=time.monotonic()+4
        while not typed('PERMISSION') and time.monotonic()<deadline: p.wait_for_timeout(20)
        perms=typed('PERMISSION')
        assert len(perms)==1 and perms[0]['network']=={'name':'Shadownet','rpc':RPC} and perms[0]['force']
        if case in ('wrong','rpc'):
            expect(p.locator('body')).to_contain_text(re.compile('другой аккаунт|не подтвердил RPC',re.I))
            assert 'connected' not in fixture.commands and 'prepare' not in fixture.commands
            no_dispatch()
            assert blocked('bind') and blocked('stake')
            snap(case)
            return
        wait_cmd('connected')
        kind=fixture.kind
        if kind=='stake':
            expect(tid('amount')).to_be_editable()
            tid('amount').fill('6000')
        expect(tid(kind)).to_be_enabled()
        tid(kind).click()
        expect(tid('send')).to_be_visible()
        dialog=p.get_by_role('dialog')
        assert dialog.evaluate('d => d.scrollWidth <= d.clientWidth+1'), 'review dialog horizontal overflow'
        if kind=='bind':
            expect(tid('send')).to_have_text('Подписать и отправить')
            for value in ('update_consensus_key', ADDR, PUB, KEY, BIND['Fee']+' mutez', BIND['Gas']+' / 0'):
                expect(dialog).to_contain_text(value)
        if case=='refused':
            snap('narrow-review')
            tid('send').scroll_into_view_if_needed()
            expect(tid('send')).to_be_in_viewport(ratio=1)
        no_dispatch()
        assert 'prepare' not in fixture.commands
        if case in ('bind','stake'):
            snap(case+'-review')
            tid('back').click()
            expect(tid('send')).not_to_be_visible()
            no_dispatch()
            assert 'prepare' not in fixture.commands
            if kind=='stake': tid('amount').fill('6000')
            tid(kind).click()
        expect(tid('send')).to_be_enabled()
        # Two immediate activation attempts while the confirmation remains in flight.
        tid('send').evaluate('(el) => { el.click(); el.click() }')
        result = {'switched':'rejected','tampered':'rejected','refused':'unknown',
                  'bind':'injectBind','stake':'submitted'}[case]
        wait_cmd(result)
        assert fixture.commands.count('prepare')==1 and fixture.commands.count(result)==1
        if case!='tampered': assert len(typed('GET_CURRENT_PERMISSION'))==1
        if case in ('switched','tampered'):
            no_dispatch()
            assert fixture.state['Attempt'] is None
            expect(p.get_by_role('alert')).to_be_visible()
            return
        if kind=='bind':
            assert not typed('OPERATION')
            assert typed('SIGN')==[{'type':'SIGN_REQUEST','sourcePkh':ADDR,'payload':BIND['Payload']}]
        else:
            assert not typed('SIGN')
            expected = {'kind':'transaction','to':ADDR,'mutez':True,'amount':6000000000,
                        'parameter':{'entrypoint':'stake','value':{'prim':'Unit'}}}
            assert typed('OPERATION')==[{'type':'OPERATION_REQUEST','sourcePkh':ADDR,'opParams':[expected]}]
        assert blocked(kind), 'retry available before reconciliation'
        if case!='refused':
            expect(p.locator('body')).to_contain_text(HASHES[kind])
            expect(p.locator('body')).not_to_contain_text(SIGNATURE)
            fixture.advance()
        prev=fixture.commands.count('info')
        tid('refresh').click()
        wait_cmd('info',prev+1)
        if case=='bind':
            assert blocked('bind') and fixture.state['Pending']==KEY
            expect(p.locator('body')).to_contain_text('486')
        elif case=='stake':
            assert fixture.state['Attempt'] is None
            expect(p.locator('body')).to_contain_text(re.compile('3[\\s.,]?329'))
        elif case=='refused':
            assert fixture.state['Attempt']['Status']=='unknown'
            assert blocked('bind') and blocked('stake')
        snap(case)
        assert len(typed('OPERATION'))+len(typed('SIGN'))==1 and fixture.commands.count('prepare')==1
        assert fixture.commands.count('injectBind')==int(case=='bind')
        assert fixture.commands.count('submitted')==int(case=='stake')
    try:
        flow()
        assert not fixture.errors, fixture.errors
        print('PASS',case,fixture.commands,flush=True)
    except Exception:
        print('FAIL',case,fixture.commands,fixture.errors,calls(),flush=True)
        print(p.locator('body').inner_text()[:2500],flush=True)
        p.screenshot(path=OUT/('wallet18-'+case+'-failed.png'),full_page=True)
        raise
    finally:
        p.close()

def guided(browser, lang, intent, switch=False):
    # This fixture never contacts a network, extension or signing service.
    f = Fixture(intent)
    f.state.update(Language=lang, Intent=intent, Chain=MAIN_CHAIN, RPC=MAIN_RPC)
    if intent != 'bind':
        f.state.update(KeyAddress='', PublicKey='')
    if intent == 'connect':
        f.state.update(Address='')
    p = browser.new_page(viewport={'width': 390, 'height': 820}, locale='de-DE', service_workers='block')
    p.set_default_timeout(3900)
    p.on('pageerror', lambda e: f.errors.append(str(e)))
    p.route('**/*', f.route)
    p.add_init_script(script=emulator(intent,MAIN_RPC))
    tid = p.get_by_test_id
    def requests():
        return [v for v in p.evaluate('window.__templeCalls') if isinstance(v,dict)]
    def check_layout():
        body = p.locator('body').inner_text()
        assert 'Shadownet' not in body and '{net}' not in body and 'undefined' not in body, body
        assert lang=='ru' or not re.search('[А-Яа-я]', body), body
        assert p.evaluate('document.documentElement.scrollWidth <= innerWidth+1'), 'horizontal overflow'
        assert not f.errors, f.errors
    try:
        p.goto(ORIGIN+'/#'+TOKEN)
        expect(tid('mainnet-warning')).to_contain_text('Mainnet')
        assert p.evaluate('document.documentElement.lang') == lang
        assert 'Mainnet' in p.title()
        check_layout()
        for other in ('stake','bind','policy','payout'):
            if other!=intent:
                expect(tid(other)).to_have_count(0)
        tid('connect').click()
        if intent=='connect':
            expect(tid('connect')).to_have_count(0)
            expect(p.locator('code')).to_have_text(ADDR)
            assert f.state['Address']==ADDR
            assert f.commands.count('connected')==1
        else:
            if intent=='stake':
                tid('amount').fill('6000')
            expect(tid(intent)).to_be_enabled()
        check_layout()
        assert len(requests())==1
        perm = requests()[0]
        assert perm['type']=='PERMISSION_REQUEST' and perm['network']=={'name':'Mainnet','rpc':MAIN_RPC}
        assert 'prepare' not in f.commands
        if intent=='connect':
            print('PASS', lang, 'connect', f.commands, flush=True)
            return
        tid(intent).click()
        expect(tid('send')).to_be_disabled()
        expect(tid('mainnet-confirm')).not_to_be_checked()
        dialog=p.get_by_role('dialog')
        assert dialog.evaluate('d => d.scrollWidth <= d.clientWidth+1')
        expect(dialog).to_contain_text('Mainnet')
        check_layout()
        tid('mainnet-confirm').check()
        if intent=='payout':
            for value in (ADDR, '482', '0.000001 XTZ', '7.000001 XTZ', '7 XTZ', *(l['Address'] for l in PAYOUT['Lines'])):
                assert value in dialog.inner_text().replace(',','.'), (value,dialog.inner_text())
            expect(dialog.locator('.payout-lines li')).to_have_count(2)
            expect(tid('payout-confirm')).not_to_be_checked()
            expect(tid('send')).to_be_disabled()
            tid('payout-confirm').check()
        if intent=='policy':
            expect(dialog).to_contain_text(ADDR)
            expect(dialog).to_contain_text('0 XTZ')
            expect(dialog).to_contain_text('set_delegate_parameters')
            expect(dialog).to_contain_text('Pair 2500001 (Pair 35000001 Unit)')
            expect(dialog).to_contain_text('489')
            details=dialog.get_by_test_id('policy-details')
            for text in ['100%', '0×', '3.5000001%', '2.500001×']:
                assert text in details.inner_text().replace(',','.'),details.inner_text()
            expect(tid('policy-confirm')).not_to_be_checked()
            expect(tid('send')).to_be_disabled()
            tid('policy-confirm').check()
        expect(tid('send')).to_be_enabled()
        tid('back').click()
        tid(intent).click()
        expect(tid('send')).to_be_disabled()
        assert 'prepare' not in f.commands and len(requests())==1
        if intent in ('policy','payout'):
            expect(tid(intent+'-confirm')).not_to_be_checked()
            tid(intent+'-confirm').check()
            expect(tid('send')).to_be_disabled()
        tid('mainnet-confirm').check()
        if switch:
            f.switch_response=switch
        tid('send').evaluate('(el) => { el.click(); el.click() }')
        if switch:
            expect(p.get_by_role('alert')).to_be_visible()
            assert len(requests())==1
            f.switch_response=False
            tid('refresh').click()
            if intent=='payout':
                expect(tid(intent)).to_have_count(0)
            else:
                expect(tid(intent)).to_be_disabled()
            expect(tid('connect')).to_be_disabled()
        else:
            expect(p.locator('body')).to_contain_text(HASHES[intent])
            assert len(requests())==3, requests()
            assert requests()[1]['type']=='GET_CURRENT_PERMISSION_REQUEST'
            assert requests()[2]['type']==('OPERATION_REQUEST' if intent!='bind' else 'SIGN_REQUEST')
            if intent=='payout':
                lines=[dict(kind='transaction',to=l['Address'],amount=int(l['Amount']),mutez=True)
                       for l in PAYOUT['Lines']]
                assert requests()[2]==dict(type='OPERATION_REQUEST',sourcePkh=ADDR,opParams=lines),requests()[2]
                expect(tid('payout-return')).to_be_visible()
            if intent=='policy':
                op = dict(kind='transaction',to=ADDR,mutez=True,amount=0,
                          parameter=dict(entrypoint='set_delegate_parameters',value=dict(prim='Pair',args=[
                              {'int':'2500001'},dict(prim='Pair',args=[{'int':'35000001'},{'prim':'Unit'}])])))
                assert requests()[2]==dict(type='OPERATION_REQUEST',sourcePkh=ADDR,opParams=[op]),requests()[2]
            assert f.commands.count('injectBind' if intent=='bind' else 'submitted')==1
            f.advance()
            tid('refresh').click()
            if intent=='policy':
                expect(tid('policy-details')).to_have_count(0)
                expect(tid('policy-return')).to_be_visible()
            expect(tid(intent)).to_have_count(0)
            expect(p.locator('body')).to_contain_text(HASHES[intent])
            assert f.state['Attempt'] is None
        check_layout()
        assert f.commands.count('prepare')==1
    finally:
        p.close()
    print('PASS', lang, ('session',switch) if switch else intent, f.commands, flush=True)

def unknown_policy(browser):
    f=Fixture('policy')
    p=browser.new_page(viewport={'width':960,'height':800}, service_workers='block',color_scheme='dark')
    p.set_default_timeout(3900)
    p.on('pageerror', lambda e: f.errors.append(str(e)))
    p.route('**/*', f.route)
    p.add_init_script(script=emulator('unknown-policy'))
    tid=p.get_by_test_id
    try:
        p.goto(ORIGIN+'/#'+TOKEN)
        expect(tid('policy')).to_be_disabled()
        expect(tid('mainnet-warning')).to_have_count(0)
        tid('connect').click()
        tid('policy').click()
        expect(tid('mainnet-confirm')).to_have_count(0)
        expect(tid('send')).to_be_disabled()
        tid('policy-confirm').check()
        tid('send').click()
        expect(p.get_by_role('alert')).to_be_visible()
        assert 'unknown' in f.commands and 'submitted' not in f.commands
        expect(tid('policy')).to_have_count(0)
        f.state.update(CanReset=True)
        tid('refresh').click()
        result=p.locator('.result')
        reset=result.get_by_role('button')
        expect(reset).to_be_disabled()
        result.get_by_role('checkbox').check()
        reset.click()
        expect(tid('policy-return')).to_be_visible()
        expect(tid('policy')).to_have_count(0)
        expect(tid('send')).to_have_count(0)
        assert f.commands.count('prepare')==1 and f.commands.count('reset')==1
        assert p.evaluate('window.__templeCalls.filter(c=>c.type==="OPERATION_REQUEST").length')==1
        # A fresh recovery tab with a reconciled journal cannot send a new operation.
        f.state.update(Connected=False)
        p.goto('about:blank')
        p.goto(ORIGIN+'/#'+TOKEN)
        expect(tid('policy-return')).to_be_visible()
        expect(tid('policy')).to_have_count(0)
        expect(tid('connect')).to_have_count(0)
        assert not p.evaluate('window.__templeCalls')
        assert not f.errors,f.errors
        print('PASS policy unknown',f.commands,flush=True)
    finally:
        p.close()

def payout_shadow(browser,mode):
    f=Fixture('payout')
    if mode=='insufficient': f.info.update(Balance=PAYOUT['Total'])
    if mode=='closed': f.state.update(PayoutReadOnly=True)
    p=browser.new_page(viewport={'width':950,'height':770},service_workers='block',color_scheme='dark')
    p.set_default_timeout(3900)
    p.on('pageerror', lambda e: f.errors.append(str(e)))
    p.route('**/*',f.route)
    p.add_init_script(script=emulator(mode))
    tid=p.get_by_test_id
    try:
        p.goto(ORIGIN+'/#'+TOKEN)
        if mode=='closed':
            expect(tid('payout-return')).to_be_visible()
            expect(tid('connect')).to_have_count(0)
            expect(tid('payout')).to_have_count(0)
            assert not p.evaluate('window.__templeCalls')
        else:
            expect(tid('payout')).to_be_disabled()
            expect(tid('mainnet-warning')).to_have_count(0)
            tid('connect').click()
            expect(tid('connect')).to_contain_text('Отключить')
            if mode=='insufficient':
                expect(tid('payout')).to_be_disabled()
                assert 'prepare' not in f.commands
            else:
                tid('payout').click()
                expect(tid('mainnet-confirm')).to_have_count(0)
                expect(tid('send')).to_be_disabled()
                tid('payout-confirm').check()
                tid('send').click()
                expect(tid('payout-return')).to_be_visible()
                result={'payout':'submitted','switched':'rejected'}.get(mode,'unknown')
                if result=='submitted': expect(p.locator('body')).to_contain_text(HASHES['payout'])
                else: expect(p.get_by_role('alert')).to_be_visible()
                tid('refresh').click()
                expect(tid('payout')).to_have_count(0)
                expect(tid('send')).to_have_count(0)
                assert f.commands.count('prepare')==1 and f.commands.count(result)==1,f.commands
                assert f.state.get('PayoutReadOnly')
                assert p.evaluate('window.__templeCalls.filter(c=>c.type==="OPERATION_REQUEST").length')==int(mode!='switched')
        assert not f.errors,f.errors
        print('PASS payout',mode,f.commands,flush=True)
    finally:
        p.close()

if __name__=='__main__':
    assert (DIST/'wallet.html').exists(),'Build the wallet UI first'
    with tempfile.TemporaryDirectory() as work, sync_playwright() as pw:
        OUT = Path(work)
        browser=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM_BIN'), headless=True)
        try:
            for name in (sys.argv[1:] or CASES):
                assert name in CASES
                if name=='guided':
                    for lang in ('ru','en','es','fr','ja'):
                        for intent in ('connect','bind','stake'):
                            guided(browser,lang,intent)
                elif name=='policy':
                    for lang in ('ru','en','es','fr','ja'):
                        guided(browser,lang,'policy')
                    for key in ('draft','attempt'):
                        guided(browser,'en','policy',switch=key)
                    unknown_policy(browser)
                elif name=='payout':
                    for lang in ('ru','en','es','fr','ja'):
                        guided(browser,lang,'payout')
                    for key in ('payout','total'):
                        guided(browser,'en','payout',switch=key)
                    for mode in ('payout','switched','refused-payout','unknown-payout','closed','insufficient'):
                        payout_shadow(browser,mode)
                elif name=='session':
                    guided(browser,'en','stake',switch=True)
                else:
                    run(browser,name)
        finally:
            browser.close()
