;(()=>{
const space=window.goBotSpace, config=window.__goBotSpaceMedia||{};
const labels=config.labels||{}, text=(key)=>labels[key]||key;
const keyOf=ref=>{
 let value=typeof ref==='string'?ref:ref?.assetId;
 if(!value)return '';
 if(value.startsWith('gobot-asset://'))return value.slice(14);
 const match=/\/assets\/([0-9a-f-]{36})\/content/.exec(value);
 return match?match[1]:value;
};
const url=(ref,variant='original')=>{
 const id=keyOf(ref);if(!/^[0-9a-f-]{36}$/.test(id)||!config.baseURL)return '';
 return config.baseURL+id+'/content?'+(config.query?config.query+'&':'')+'variant='+variant;
};
let running=0;const queue=[];
const queued=task=>new Promise((resolve,reject)=>{queue.push({task,resolve,reject});pump()});
function pump(){while(running<4&&queue.length){running++;const job=queue.shift();job.task().then(job.resolve,job.reject).finally(()=>{running--;pump()})}}
const thumbnails=new Map();
space.assets={
 preview:!!config.preview,
 url, key:keyOf,text,
 get:ref=>queued(()=>space.__call('assets.get',{assetId:keyOf(ref)})),
 retry:ref=>space.__call('assets.retry',{assetId:keyOf(ref)}),
 thumbnail:ref=>{
  const id=keyOf(ref);if(!thumbnails.has(id)){
   const promise=(async()=>{
    for(let attempt=0;attempt<450;attempt++){
      const value=await queued(()=>space.__call('assets.thumbnail',{assetId:id}));
      if(value.url)return value.url;
      if(!value.processing)throw Error(text('File unavailable.'));
      await new Promise(resolve=>setTimeout(resolve,2000));
    }
    throw Error(text('File unavailable.'));
   })();
   thumbnails.set(id,promise);promise.catch(()=>thumbnails.delete(id));
  }
  return thumbnails.get(id);
 },
 pick:({kind='file'}={})=>{
  if(config.preview)return Promise.reject(Object.assign(new Error(text('Read-only preview')),{code:'read_only'}));
  // Ancestor user activation is still live when the immediate Bridge message
  // reaches the host; never await networking before opening its picker.
  return space.__call('assets.pick',{kind},900000);
 },
 open:ref=>{document.querySelectorAll('video,audio').forEach(node=>node.pause());return space.__call('assets.open',{assetId:keyOf(ref)})},
 download:ref=>space.__call('assets.download',{assetId:keyOf(ref)})
};
// CSS backgrounds use the same persistent thumbnail cache as image tags.
// Replacing the initial URL also recovers thumbnails still processing at load.
if(config.preview)document.querySelectorAll('style').forEach(node=>{
 const original=node.textContent||'', ids=[...new Set([...original.matchAll(/\/assets\/([0-9a-f-]{36})\/content/g)].map(match=>match[1]))];
 ids.forEach(id=>space.assets.thumbnail(id).then(value=>{
  if(node.isConnected)node.textContent=node.textContent.split(url(id,'thumbnail')).join(value);
 },()=>{}));
});
const resolveStyle=value=>typeof value==='string'?value.replace(/gobot-asset:\/\/([0-9a-f-]{36})/g,(_,id)=>url(id,config.preview?'thumbnail':'original')):value;
space.element=(create,type,input,...children)=>{
 if(typeof type!=='string')return create(type,input,...children);
 const props={...input};
 if(props.style)props.style=Object.fromEntries(Object.entries(props.style).map(([k,v])=>[k,resolveStyle(v)]));
 const source=props.src||((type==='video')?props.poster:undefined), id=keyOf(source), managed=!!id&&/^[0-9a-f-]{36}$/.test(id);
 if(type==='img'&&managed){
  props.loading=props.loading||'lazy';
  props.src=config.preview?undefined:url(id);
  const originalRef=props.ref;
  props.ref=node=>{
   if(typeof originalRef==='function')originalRef(node);else if(originalRef)originalRef.current=node;
   if(node&&config.preview)space.assets.thumbnail(id).then(value=>{if(node.isConnected)node.src=value},()=>{if(node.isConnected)node.dataset.mediaUnavailable='true'});
  };
  const onError=props.onError;
  props.onError=event=>{const node=event.currentTarget;if(!config.preview)space.assets.thumbnail(id).then(value=>{if(node.isConnected&&node.src!==value)node.src=value},()=>{});onError?.(event)};
 }
 if((type==='video'||type==='audio')&&(managed||config.preview)){
  if(managed){props.src=config.preview?undefined:url(id,type==='audio'?'original':'playback');if(type==='video')props.poster=url(id,'thumbnail')}
  props.preload='none';props.playsInline=true;
  if(config.preview){props.src=undefined;props.poster=undefined;props.controls=false;props.autoPlay=false}
  const originalRef=props.ref;
  props.ref=node=>{
   if(typeof originalRef==='function')originalRef(node);else if(originalRef)originalRef.current=node;
   if(node&&type==='video'&&managed)space.assets.thumbnail(id).then(value=>{if(node.isConnected)node.poster=value},()=>{});
   if(node&&config.preview)node.pause();
   if(node&&managed&&!config.preview){
    let attempts=0;
    const retry=()=>{if(!node.isConnected||attempts++>450)return;space.assets.get(id).then(a=>{
      if(a.status==='processing')setTimeout(retry,2000);
      else if(a.hasPlayback||a.status==='ready'){node.src=url(id,'playback');node.load()}
    },()=>{})};
    node.addEventListener('error',retry,{once:true});
   }
  };
 }
 if(type==='a'&&keyOf(props.href)&&/^[0-9a-f-]{36}$/.test(keyOf(props.href))){
  const key=keyOf(props.href), onClick=props.onClick;
  props.href=config.preview?undefined:url(key)+'&download=1';
  props.onClick=event=>{onClick?.(event);if(!event.defaultPrevented){event.preventDefault();if(!config.preview)space.assets.download(key).catch(()=>{})}};
 }
 if(type==='source'&&managed)props.src=config.preview?undefined:url(id,'playback');
 if(type==='source'&&config.preview)props.src=undefined;
 if(type==='img'&&config.preview&&props.src?.startsWith('data:image/gif'))props.src=undefined;
 return create(type,props,...children);
};
document.addEventListener('play',event=>{
 const active=event.target;
 if(config.preview){active.pause();return}
 document.querySelectorAll('video,audio').forEach(node=>{if(node!==active)node.pause()});
 space.__call('assets.playing',{}).catch(()=>{});
},true);
const pause=()=>document.querySelectorAll('video,audio').forEach(node=>node.pause());
document.addEventListener('visibilitychange',()=>{if(document.hidden)pause()});
window.addEventListener('pagehide',pause);
window.addEventListener('message',event=>{if(event.source===window.parent&&event.data?.channel==='go-bot-space-pause')pause()});
})();
