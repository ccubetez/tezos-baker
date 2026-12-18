package desktop

import (
	"baker/internal/chain"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestDesktopCopy(t *testing.T) {
	t.Cleanup(func() { SetLanguage("ru") })
	for _, locale := range []string{"ru", "en", "es", "fr", "ja"} {
		t.Run(locale, func(t *testing.T) {
			SetLanguage(locale)
			var parsed map[string]string
			if err := json.Unmarshal([]byte(dialogArgs()), &parsed); err != nil || parsed["title"] != "Tezos Baker · "+chain.Current().Title {
				t.Fatal("missing title")
			}
			index := languageIndex(locale)
			for k, v := range menuCopy {
				if strings.TrimSpace(v[index]) == "" {
					t.Errorf("missing menu %s", k)
				}
			}
			for _, name := range []string{"mainnet", "shadownet"} {
				n, err := chain.Lookup(name)
				if err != nil {
					t.Fatal(err)
				}
				d := dialogText(n, index)
				for k := range dialogCopy {
					if k == "warning" && name != "mainnet" {
						continue
					}
					if strings.TrimSpace(d[k]) == "" {
						t.Errorf("missing label %s", k)
					}
				}
				for _, k := range []string{"instructions", "unlock", "again"} {
					if strings.Contains(d[k], "Mainnet") != (name == "mainnet") {
						t.Errorf("invalid network warning %s", k)
					}
				}
			}
			title, msg, err := notificationText(locale, chain.Current().Title, 486)
			if err != nil || !strings.Contains(title, chain.Current().Title) || !strings.Contains(msg, "486") {
				t.Fatal("invalid notification")
			}
		})
	}
	if _, _, err := notificationText("en", "other", 1); err == nil {
		t.Error("wrong network accepted")
	}
	if _, _, err := notificationText("es", chain.Current().Name, -1); err == nil {
		t.Error("negative cycle accepted")
	}
}

func TestDesktopJXA(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is required to emulate JXA")
	}
	const check = `
const assert=require("node:assert/strict")
const vm=require("node:vm")
const argv=process.argv.slice(1)
const labels=JSON.parse(argv[0])
const $=s=>({dataUsingEncoding:()=>s})
let calls=0, response=""
$.NSFileHandle={fileHandleWithStandardOutput:{writeData:data=>response=data}}
const app={
 displayDialog(msg,opts){
   assert.equal(opts.hiddenAnswer,true)
   assert.ok(opts.withTitle.includes("Mainnet"))
   assert.ok(msg.includes(labels.warning))
   assert.equal(opts.cancelButton,labels.cancel)
   const which=argv[2]==="create"?(calls===0?labels.next:labels.create):labels.start
   assert.equal(opts.defaultButton,which)
   calls++
   return {buttonReturned:which,textReturned:"example-1234"}
 }
}
vm.runInNewContext(argv[1]+"\nrun([copy])",{copy:argv[0],$,ObjC:{import(){}},Application:{currentApplication:()=>app}},{timeout:2000})
assert.equal(calls,argv[2]==="create"?2:1)
assert.equal(response,"K"+"example-1234\n".repeat(calls))
`
	n, _ := chain.Lookup("mainnet")
	for i := range 5 {
		copy, _ := json.Marshal(dialogText(n, uint32(i)))
		for name, src := range map[string]string{"create": macPassword, "unlock": macUnlock} {
			if output, err := exec.Command(node, "-e", check, string(copy), src, name).CombinedOutput(); err != nil {
				t.Fatalf("lang %d %s: %v %s", i, name, err, output)
			}
		}
	}
}
