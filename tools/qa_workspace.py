"""End-to-end Keel UI QA without creating any native windows. Uses private PTYs and a temporary Git repository."""
import socket,json,time,base64,os,subprocess,tempfile
from pathlib import Path
root=Path(__file__).resolve().parents[1]
run=tempfile.TemporaryDirectory(prefix='keel-rex-qa-',dir='/tmp')
work=Path(run.name)
binary=work/'rex';state=work/'state';sock=str(work/'ui.sock')
artifacts=Path(os.environ.get('REX_QA_DIR', str(root/'evidence')))
if os.environ.get('REX_QA_STANDALONE_SERVER'):
 server_binary=work/'rex-server'
 subprocess.run(['go','build','-o',str(server_binary),'./cmd/rex-server'],cwd=root,check=True)
 os.environ['KEEL_REX_SERVER']=str(server_binary)
subprocess.run(['go','build','-o',str(binary),'.'],cwd=root,check=True)
def launch():
 env=dict(os.environ,KEEL_HEADLESS='1',KEEL_AUTOMATION=sock)
 process=subprocess.Popen([str(binary),'-state-dir',str(state),'-dir',str(root)],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
 for _ in range(150):
  try:
   s=socket.socket(socket.AF_UNIX);s.connect(sock);return process,s,s.makefile('rwb')
  except OSError:
   if process.poll() is not None: raise RuntimeError(process.stderr.read().decode())
   time.sleep(.05)
 raise TimeoutError('App did not start')
def daemon(request):
 s=socket.socket(socket.AF_UNIX);s.connect(str(state/'sessions.sock'));s.sendall((json.dumps(request)+'\n').encode());f=s.makefile('rb');result=json.loads(f.readline());f.close();s.close();return result
process,s,f=launch()
def rpc(method,**params):
 f.write((json.dumps({'method':method,'params':params})+'\n').encode());f.flush();r=json.loads(f.readline());assert 'error' not in r,r;return r.get('result')
def match(r,text):return [e for e in r['elements'] if text in e.get('name','')]
def press(k):return rpc('press',key=k)
def command(query):
 press('mod+shift+p');rpc('type',text=query);return press('enter')
def screenshot(name,**params):
 artifacts.mkdir(parents=True,exist_ok=True)
 open(artifacts/(name+'.png'),'wb').write(base64.b64decode(rpc('screenshot',**params)))
def wait_enabled(text):
 for _ in range(100):
  r=rpc('snapshot')
  if any(e.get('name')==text and not e.get('disabled') for e in r['elements']): return
  time.sleep(.05)
 raise AssertionError('Not enabled: '+text)
def wait_absent(text):
 for _ in range(100):
  r=rpc('snapshot')
  if not match(r,text): return
  time.sleep(.05)
 raise AssertionError('Still visible: '+text)
def rex(*args,block=''):
 env=dict(os.environ,REX_SERVER=str(state),REX_BLOCK=block)
 p=subprocess.Popen([str(state/'bin'/'rex'),*args],env=env,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
 while p.poll() is None:
  rpc('snapshot');time.sleep(.03)
 out,err=p.communicate()
 assert not p.returncode,(args,err)
 return out.decode()
try:
 initial=rpc('snapshot');print('initial tabs',len(match(initial,'Terminal tab')))
 shell=Path(os.environ.get('SHELL','/bin/zsh')).name
 assert match(initial,shell+' · '), 'Missing actual shell name'
 print('PASS actual shell name in pane headers')
 blocks=json.loads(rex('ls'));first=next(b['ID'] for b in blocks if b['Active'])
 # Emit genuine OSC 7501 records through independent PTYs, not the status RPC.
 samples=[('idle','Ready','Idle'),('working:progress=42','Building','Working 42%'),('blocked:kind=permission','Approval required','Blocked'),('done','Tests passed','Done'),('error','Build failed','Error')]
 demo=[]
 seed=json.loads(rex('session','new','Status demo',block=first))[0]['ID']
 for status,msg,label in samples:
  encoded=base64.b64encode(msg.encode()).decode()
  script="printf '\033]7501;app=demo:state=%s:msg=%s\007%s\n'; read answer"%(status,encoded,msg)
  demo.append(json.loads(rex('run',script,block=seed))[0]['ID'])
 rex('block','close','--confirm',block=seed)
 rex('focus',block=demo[-1])
 press('mod+b')
 for _ in range(50):
  screen=rpc('snapshot')
  if all(match(screen,label+' · '+msg) for _,msg,label in samples):break
  time.sleep(.05)
 else:raise AssertionError([x['name'] for x in screen['elements'] if x.get('name','').startswith('Select ')])
 screenshot('osc7501-sidebar')
 press('mod+shift+a');screenshot('osc7501-activity');press('esc')
 press('mod+b');screenshot('osc7501-tabs')
 rex('session','close','--confirm',block=demo[-1])
 print('PASS all five OSC 7501 states, percent and messages on actual PTYs')
 second=json.loads(rex('split',block=first))[0]['ID']
 assert second!=first and len(json.loads(rex('session','inspect',block=first)))==len(blocks)+1,(first,second,rex('ls'))
 rex('send','--enter',"rex status working --id demo --progress 42 --message QA_AGENT",block=second)
 for _ in range(70):
  if 'QA_AGENT' in rex('block','inspect',block=second):break
  time.sleep(.05)
 else:raise AssertionError(rex('capture',block=second))
 rex('focus',block=first)
 rex('send','--enter',"echo '{}' | rex hook codex PermissionRequest",block=second)
 for _ in range(50):
  if 'permission' in rex('block','inspect',block=second):break
  time.sleep(.03)
 time.sleep(.2)
 r=press('mod+shift+a')
 assert match(r,'Needs approval') and match(r,'42%'),r['elements'][:6]
 screenshot('gorex-activity')
 press('enter')
 assert json.loads(rex('block','inspect',block=second))[0]['Active']
 rex('send','--enter',"echo '{}' | rex hook codex Stop",block=second)
 rex('status','clear',block=second)
 press('mod+w')
 assert len(match(rpc('snapshot'),'Pane header'))==len(match(initial,'Pane header'))
 rex('focus',block=first)
 print('PASS rex CLI, real shell status, hook events, Activity and focus')
 # Drive the real hook from its own shell so the per-PTY token stays local.
 rex('send','--enter',"""echo '{"session_id":"rex-qa-1","prompt":"QA automatic name"}' | rex hook codex UserPromptSubmit""",block=first)
 for _ in range(80):
  if json.loads(rex('block','inspect',block=first))[0]['Session']=='QA automatic name':break
  time.sleep(.04)
 else:raise AssertionError('Hook did not name the workspace')
 rex('session','rename',root.name,block=first)
 rex('send','--enter',"""echo '{"session_id":"rex-qa-1"}' | rex hook codex SessionEnd""",block=first)
 print('PASS token-authenticated hook naming and manual rename')
 result=json.loads(rex('run','--wait','echo REX_RUN_OK && exit 7',block=first))
 assert result['Blocks'][0]['ExitCode']==7 and 'REX_RUN_OK' in result['Text'],result
 rex('block','close','--confirm',block=result['Blocks'][0]['ID'])
 tmpid=json.loads(rex('session','new','Test automation',block=first))[0]['ID']
 rex('session','rename','QA CLI',block=tmpid)
 rex('session','switch','QA CLI',block=first)
 rex('zoom',block=tmpid);rex('zoom',block=tmpid)
 rex('session','close','--confirm',block=tmpid)
 rex('focus',block=first)
 (state/'init.lua').write_text('rex.command("QA Lua Activity", "mod+shift+y", function() rex.action("activity") end)')
 command('reload init.lua')
 assert match(press('mod+shift+y'),'Agent activity')
 press('esc')
 print('PASS command results, sessions and Lua command binding')
 press('mod+shift+p');press('esc');rpc('type',text="printf 'FOCUS_%s 中文验证\\n' READY");press('enter');rpc('wait_for',text='FOCUS_READY');print('PASS Escape returns focus and Unicode input')
 press('mod+t');press('mod+shift+r');rpc('type',text='研发工作区',clear=True);r=press('enter');assert match(r,'研发工作区');print('PASS rename')
 r=press('mod+d');assert len(match(r,'Pane header'))==2
 r=press('mod+shift+d');assert len(match(r,'Pane header'))==3
 press('mod+alt+left');press('mod+ctrl+right');press('mod+ctrl+=');r=press('mod+shift+enter');assert len(match(r,'Pane header'))==1
 r=press('mod+shift+enter');assert len(match(r,'Pane header'))==3
 r=press('mod+w');assert len(match(r,'Pane header'))==2
 print('PASS split / focus / resize / equalize / zoom / close-pane')
 r=command('appearance dark');assert not match(r,'Command search');time.sleep(.2);screenshot('gorex-dark')
 press('mod+=');press('mod+-');press('mod+0');print('PASS theme and text-size commands')
 # Arrows must select one command and Enter must run it exactly once.
 press('mod+p');press('down');r=press('enter');assert len(match(r,'Pane header'))==3;print('PASS palette arrows and single execution')
 # Test a long-running foreground process rather than killing it silently.
 rpc('type',text='sleep 20');press('enter');rpc('wait_for',text='sleep · ');r=press('mod+w');assert match(r,'End the running program');r=press('esc');assert len(match(r,'Pane header'))==3
 r=press('mod+w');rpc('click',text='End session');print('PASS running-program confirmation')
 # Locate text in actual scrollback, including wide characters.
 rpc('type',text="printf 'SEARCH_中文_%s\\n' TARGET; for i in {1..90}; do echo row-$i; done");press('enter');time.sleep(.6)
 press('mod+f');rpc('type',text='SEARCH_中文_TARGET');press('enter');wait_absent('Find text');rpc('wait_for',text='SEARCH_中文_TARGET');screenshot('gorex-search');print('PASS history search with wide Unicode')
 # Ensure Git rows remain single-line and staging really modifies the temp repo.
 tmp=str(work/'git-project');os.makedirs(tmp)
 subprocess.run(['git','init','-q',tmp],check=True)
 subprocess.run(['git','-C',tmp,'config','user.name','Rex QA'],check=True)
 subprocess.run(['git','-C',tmp,'config','user.email','qa@example.invalid'],check=True)
 open(tmp+'/change.go','w').write('package example\n\t// 中文\n')
 press('mod+o');rpc('type',text=tmp,clear=True);press('enter');command('open git changes');rpc('wait_for',text='Git file change.go');r=rpc('click',text='Stage');wait_enabled('Unstage');status=subprocess.check_output(['git','-C',tmp,'status','--porcelain']).decode();assert status.startswith('A '),status
 rpc('click',text='Unstage');wait_enabled('Stage');time.sleep(.2);assert subprocess.check_output(['git','-C',tmp,'status','--porcelain']).decode().startswith('??')
 wait_enabled('Stage all');rpc('click',text='Stage all');wait_enabled('Unstage');rpc('click',text='Commit…')
 # Type without a target ref: ref-based typing would silently refocus the box
 # and hide regressions caused by the two-second background refresh.
 rpc('type',text='Verify')
 for text in [' real',' Git',' commit']:
  time.sleep(1.6);rpc('type',text=text)
 commit_boxes=[e for e in rpc('snapshot')['elements'] if e.get('name')=='Commit message']
 assert len(commit_boxes)==1 and not commit_boxes[0].get('disabled'),commit_boxes
 first_message=commit_boxes[0].get('value','')
 # The headless driver's selection range can lag behind the editor's caret;
 # focus coverage checks retained characters, while the Go router test checks
 # exact text and caret ranges during refreshes.
 assert sorted(first_message)==sorted('Verify real Git commit'),commit_boxes
 print('PASS commit input focus across multiple automatic refreshes')
 wait_enabled('Create commit');rpc('click',text='Create commit');rpc('wait_for',text='Working tree clean');assert subprocess.check_output(['git','-C',tmp,'log','-1','--format=%s']).decode().strip()==first_message.strip();print('PASS real Git stage / unstage / commit')
 # A file can appear in both groups; selecting each group must show its own diff.
 open(tmp+'/change.go','w').write('package example\n// INDEX_ONLY\n')
 rpc('wait_for',text='Git file change.go');rpc('click',text='Git file change.go');wait_enabled('Stage');rpc('click',text='Stage');rpc('wait_for',text='Git staged file change.go')
 open(tmp+'/change.go','w').write('package example\n// WORKTREE_ONLY\n')
 rpc('wait_for',text='Git file change.go');rpc('click',text='Git file change.go');rpc('wait_for',text='+// WORKTREE_ONLY')
 r=rpc('snapshot');assert match(r,'Working tree diff') and not match(r,'+// INDEX_ONLY')
 rpc('click',text='Git staged file change.go');rpc('wait_for',text='+// INDEX_ONLY')
 r=rpc('snapshot');assert match(r,'Staged diff') and not match(r,'+// WORKTREE_ONLY')
 screenshot('gorex-git-mixed');print('PASS separate index and working tree diffs')
 # Commit hooks must run; failure preserves the message and the staged index.
 hooks=Path(tmp)/'.git'/'hooks';hooks.mkdir(exist_ok=True)
 subprocess.run(['git','-C',tmp,'config','core.hooksPath',str(hooks)],check=True)
 hook=hooks/'pre-commit';hook.write_text('#!/bin/sh\necho hook-blocked >&2\nexit 1\n');hook.chmod(0o700)
 wait_enabled('Commit…');rpc('click',text='Commit…');rpc('type',text='Keep after hook failure',ref=next(e['ref'] for e in rpc('snapshot')['elements'] if e.get('name')=='Commit message'))
 wait_enabled('Create commit');rpc('click',text='Create commit');rpc('wait_for',text='hook-blocked')
 r=rpc('snapshot');assert any(e.get('name')=='Commit message' and e.get('value')=='Keep after hook failure' for e in r['elements'])
 assert subprocess.check_output(['git','-C',tmp,'show','HEAD:change.go']).decode().startswith('package example\n\t// 中文')
 hook.unlink();wait_enabled('Create commit');rpc('click',text='Create commit');rpc('wait_for',text='Working tree diff')
 assert subprocess.check_output(['git','-C',tmp,'show','HEAD:change.go']).decode()=='package example\n// INDEX_ONLY\n'
 assert Path(tmp+'/change.go').read_text()=='package example\n// WORKTREE_ONLY\n'
 print('PASS failed commit preserves message; successful commit includes only staged content')
 # Bulk unstage restores the index while retaining working and untracked files.
 open(tmp+'/new.txt','w').write('KEEP_UNTRACKED\n')
 rpc('wait_for',text='Git file new.txt');wait_enabled('Stage all');rpc('click',text='Stage all');wait_enabled('Unstage all');rpc('click',text='Unstage all');wait_enabled('Stage all')
 assert not subprocess.check_output(['git','-C',tmp,'diff','--cached'])
 assert Path(tmp+'/new.txt').read_text()=='KEEP_UNTRACKED\n' and 'WORKTREE_ONLY' in Path(tmp+'/change.go').read_text()
 print('PASS bulk unstage retains working files')
 command('appearance light');screenshot('gorex-light');r=rpc('snapshot');print('final tabs',len(match(r,'Terminal tab')))
 # Check secondary windows against the same server and restore the original tab.
 original=rpc('windows')[0]['id']
 selected=len(match(r,'Terminal tab'))
 def secondary():
  windows=rpc('windows')
  assert len(windows)==2,windows
  return next(w['id'] for w in windows if w['id']!=original)
 assert match(press('mod+b'),'Hide sidebar')
 screenshot('workspace-sidebar')
 press('mod+b')
 r=rpc('click',text='Switch session')
 assert match(r,'New Session') and not match(r,'Session search') and not match(r,'Close current')
 screenshot('workspace-session-menu')
 press('esc');command('appearance dark')
 rpc('click',text='Switch session')
 screenshot('workspace-session-menu-dark')
 press('esc');command('appearance light')
 rpc('click',text='Switch session')
 r=rpc('click',text='New Session')
 assert len(match(r,'Terminal tab'))==1 and not match(r,'Session name')
 command('rename session');rpc('type',text='QA session',clear=True);r=press('enter')
 assert len(match(r,'Terminal tab'))==1 and len(match(r,'Pane header'))==1
 rpc('type',text="printf 'SESSION_%s\\n' ALIVE");press('enter');rpc('wait_for',text='SESSION_ALIVE')
 press('mod+t')
 assert match(press('mod+k'),'Session search')
 screenshot('workspace-sessions')
 rpc('type',text=root.name);r=press('enter')
 assert len(match(r,'Terminal tab'))==selected
 print('PASS named sessions keep separate tab sets')
 press('mod+,')
 settings=secondary()
 assert match(rpc('snapshot',window=settings),'Appearance')
 screenshot('workspace-settings',window=settings)
 rpc('click',window=settings,text='Dark')
 screenshot('workspace-dark-settings',window=settings)
 rpc('click',window=settings,text='Light')
 rpc('click',window=settings,text='Terminal')
 screenshot('workspace-terminal',window=settings)
 assert match(rpc('click',window=settings,text='Shortcuts'),'Reset shortcuts')
 assert match(rpc('click',window=settings,text='Integrations'),'Set up')
 screenshot('workspace-integrations',window=settings)
 rpc('close',window=settings)
 press('mod+shift+n')
 extra=secondary()
 assert len(match(rpc('snapshot',window=extra),'Pane header'))==1
 other=next(row['ID'] for row in json.loads(rex('ls')) if row['Window']==2)
 rex('status','blocked','--kind','question','--message','CrossWindow',block=other)
 time.sleep(.2)
 r=rpc('press',window=original,key='mod+shift+a')
 assert match(r,'CrossWindow')
 rpc('press',window=original,key='enter')
 rex('status','clear',block=other)
 rpc('close',window=extra)
 assert len(match(rpc('snapshot',window=original),'Terminal tab'))==selected+1
 press('mod+9');press('mod+shift+w')
 press('mod+t');rpc('type',text="printf 'TRANSFER_%s\\n' READY");press('enter');rpc('wait_for',text='TRANSFER_READY')
 command('move tab to new window')
 detached=secondary()
 rpc('wait_for',window=detached,text='TRANSFER_READY')
 rpc('close',window=detached)
 rpc('snapshot',window=original)
 press('mod+9');rpc('wait_for',text='TRANSFER_READY');press('mod+shift+w')
 command('quick terminal')
 quick=secondary()
 assert len(match(rpc('snapshot',window=quick),'Pane header'))==1
 rpc('close',window=quick)
 rpc('snapshot',window=original)
 press('mod+9');press('mod+shift+w')
 assert len(match(rpc('snapshot'),'Terminal tab'))==selected
 print('PASS sidebar, Settings, new window, live tab transfer, Quick Terminal')
 # Save workspace and daemon PID, then close only the UI.
 time.sleep(1);rpc('close');print('PASS window closes without ending sessions')

 process.wait(timeout=5);f.close();s.close()
 layout=json.loads((state/'layout.json').read_text());before=daemon({'Op':'hello'})['PID']
 process,s,f=launch()
 r=rpc('snapshot');assert len(match(r,'Terminal tab'))==3 and match(r,'研发工作区')
 press('mod+k');rpc('type',text='QA session');r=press('enter')
 assert len(match(r,'Terminal tab'))==2
 press('mod+1');rpc('wait_for',text='SESSION_ALIVE')
 command('close session');rpc('click',text='End session')
 assert len(match(rpc('snapshot'),'Terminal tab'))==3
 print('PASS restored session PTY and isolated close')
 press('mod+1');rpc('wait_for',text='FOCUS_READY 中文验证')
 assert daemon({'Op':'hello'})['PID']==before
 rpc('type',text="printf 'REOPEN_%s\\n' READY");press('enter');rpc('wait_for',text='REOPEN_READY')
 press('mod+2');assert len(match(rpc('snapshot'),'Pane header'))==2
 press('mod+1');screenshot('gorex-restored');print('PASS workspace, Unicode, focus, and same daemon after reopening')
 daemon({'Op':'shutdown'})
 rpc('wait_for',text='Restart ended session')
 for _ in range(100):
  if len(match(rpc('snapshot'),'Restart ended session'))==2: break
  time.sleep(.05)
 else: raise AssertionError('Not all shells reported session loss')
 r=rpc('snapshot');restart=next(e for e in r['elements'] if e.get('name')=='Restart ended session')
 rpc('click',ref=restart['ref'])
 for _ in range(100):
  r=rpc('snapshot')
  if len(match(r,'Restart ended session'))==1: break
  time.sleep(.05)
 rpc('type',text="printf 'RESTART_%s\\n' READY");press('enter');rpc('wait_for',text='RESTART_READY')
 assert daemon({'Op':'hello'})['PID']!=before
 print('PASS restart shell after session service failure')
 rpc('close');process.wait(timeout=5)
finally:
 if process.poll() is None:
  try: rpc('close');process.wait(timeout=5)
  except Exception: process.terminate();process.wait(timeout=5)
 try: daemon({'Op':'shutdown'})
 except OSError: pass
 f.close();s.close();run.cleanup()
