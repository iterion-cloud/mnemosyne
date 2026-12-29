"""Disposable Compose network only; the app receives digests, never test credentials on disk."""
import hashlib,json,secrets,sys,time,urllib.request,urllib.error,uuid

def call(path,body=None,credential=None):
    headers={'Content-Type':'application/json','Accept':'application/json, text/event-stream'}
    if credential: headers['Authorization']='Bearer '+credential
    req=urllib.request.Request('http://app:8080/'+path, None if body is None else json.dumps(body).encode(),headers)
    try:
        with urllib.request.urlopen(req,timeout=15) as response:
            return response.status,json.loads(response.read() or 'null')
    except urllib.error.HTTPError as error:
        return error.code,None

def policy(keys):
    return json.dumps([dict(ID=name,Spaces={'demo':name},Digest=hashlib.sha256(value.encode()).hexdigest()) for name,value in keys.items()])

writer,reader=secrets.token_hex(32),secrets.token_hex(32)
print(policy({'write':writer,'read':reader}),flush=True)
assert input()=='start'
page=uuid.uuid4().hex
args=dict(space='demo',page=page,block='a')
def rpc(action,**extra):
    return dict(jsonrpc='2.0',id=1,method='tools/call',params=dict(name='knowledge_'+action,arguments={**args,**extra}))
assert call('readyz')[0]==204
req=rpc('append',op='one',text='mémoire')
for _ in range(2):
    code,res=call('mcp',req,writer)
    assert code==200 and 'result' in res and not res['result'].get('isError'),(code,res)
assert call('v1/knowledge',dict(args,action='read'),reader)[1]['current']['text']=='mémoire'
code,res=call('mcp',rpc('index',block=''),reader)
assert code==200 and f'\n{page} (1 note)\n- a : mémoire (' in res['result']['content'][0]['text'],(code,res)
with urllib.request.urlopen('http://app:8080/metrics',timeout=15) as response:
    assert b'\nmnemosyne_space_bytes{space="demo"} ' in response.read()
print(policy({'read':reader}),flush=True)
assert input()=='reload'
for _ in range(100):
    if call('mcp',req,writer)[0]==401: break
    time.sleep(.05)
else: raise RuntimeError('writer still authorized')
assert call('v1/knowledge',dict(args,action='read'),writer)[0]==401
assert call('v1/knowledge',dict(args,action='read'),reader)[1]['current']['text']=='mémoire'
print('PASS: network MCP, HTTP, index, replay, metrics, revocation, reader retained',flush=True)
