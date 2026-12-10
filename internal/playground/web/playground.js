(function () {
  'use strict';
  var boot, challenge, state, sdk, running = false, paths = {}, bubbleExpiry = {}, logContext = {turn:0,model:''};
  var canvas = document.getElementById('world'), ctx = canvas.getContext('2d');
  var status = document.getElementById('status'), runtimeStatus = document.getElementById('runtime-status'), log = document.getElementById('event-log'), speechLog = document.getElementById('speech-log'), start = document.getElementById('start');
  var speechPanel = document.getElementById('speech-panel');
  if(speechPanel) { speechPanel.style.zIndex='8'; speechPanel.style.isolation='isolate'; }
  function fitConversationPane() {
    if(!speechPanel)return;
    var main=document.querySelector('main');
    if(!main)return;
    var mainRect=main.getBoundingClientRect(), footerTops=[runtimeStatus,log].filter(function(x){return !!x;}).map(function(x){return x.getBoundingClientRect().top;}), footerTop=footerTops.length?Math.min.apply(Math,footerTops):window.innerHeight;
    var available=Math.max(0,Math.min(mainRect.height-18,footerTop-mainRect.top-12));
    speechPanel.style.height=available+'px';
    speechPanel.style.maxHeight=available+'px';
    speechPanel.style.overflow='hidden';
    [speechLog,log].forEach(function(panel){if(!panel)return;panel.style.overflowX='hidden';panel.style.overflowY='auto';panel.style.whiteSpace='pre-wrap';panel.style.overflowWrap='anywhere';panel.style.wordBreak='break-word';panel.style.maxWidth='100%';});
  }
  window.addEventListener('resize',fitConversationPane);
  fitConversationPane();
  var runtime = {state:'idle',role:'-',model:'-',loaded:[]};
  function renderRuntimeState() { if(runtimeStatus) { var lines=runtime.loaded.length?runtime.loaded.map(function(entry){var model=typeof entry==='string'?entry:entry.model, roles=typeof entry==='string'?'-':(entry.roles||[]).join(', ')||'-', state=model===runtime.model?runtime.state:'loaded';return 'Loaded: '+model+' (Status: '+state+' | Role: '+roles+')';}):['Loaded: - (Status: '+runtime.state+' | Role: '+runtime.role+')']; runtimeStatus.textContent=lines.join('\n'); } }
  function setRuntimeState(state, role, model) { runtime.state=state; if(role)runtime.role=role; if(model&&model!=='-')runtime.model=model; renderRuntimeState(); }
  function refreshRuntime() { return fetch('/api/v1/playground/runtime',{cache:'no-store'}).then(function(r){if(!r.ok)throw new Error('runtime status unavailable');return r.json();}).then(function(x){runtime.loaded=x.loadedModels||[];renderRuntimeState();return x;}).catch(function(){return null;}); }
  function say(type, message, turn, model) {
    if (arguments.length===1) { message=type; type='status'; }
    var colors={status:'#cbd5e1','model lifecycle':'#fbbf24','model input':'#93c5fd','model output':'#86efac',inference:'#c4b5fd',conversation:'#f9a8d4',simulation:'#67e8f9',error:'#fca5a5'};
    var line=document.createElement('div'); line.className='log-entry'; line.style.color=colors[type]||colors.status; line.textContent='['+type+'] [turn '+(turn===undefined?logContext.turn:turn)+'] ['+(model===undefined?(logContext.model||'-'):model)+'] '+new Date().toLocaleTimeString()+'  '+message; log.appendChild(line); while(log.children.length>160)log.removeChild(log.firstChild); log.scrollTop=log.scrollHeight; if(sdk&&sdk.token)fetch('/api/v1/playground/log',{method:'POST',headers:{'Content-Type':'application/json','X-Induction-Playground-Token':sdk.token},body:JSON.stringify({line:line.textContent})}).catch(function(){});
  }
  function recordSpeech(agentId, turn, message) { var asn=assignment(agentId), ui=asn.communicationUIName||asn.communicationModel||agentId, speaker=challenge.agents.filter(function(a){return a.id===agentId;})[0], line=document.createElement('div'); line.textContent=ui+' ['+turn+']: '+message; line.style.color=(speaker&&speaker.color)||'#e5e7eb'; line.style.marginBottom='14px'; speechLog.appendChild(line); speechLog.scrollTop=speechLog.scrollHeight; }
  function logTiming(label, response) { var t=response&&response.timing; if(t)say('inference',label+' timing: model load '+t.modelLoadMs+'ms; inference '+t.inferenceMs+'ms; total '+t.totalMs+'ms',logContext.turn,response&&response.model||logContext.model); }
  function setStatus(message) { status.textContent = message; say('status',message); }
  function value(o, lower) { if (!o) return undefined; if (o[lower] !== undefined) return o[lower]; var upper=lower.charAt(0).toUpperCase()+lower.slice(1); if (o[upper] !== undefined) return o[upper]; var initialism=lower==='id'?'ID':lower==='agentId'?'AgentID':lower==='requestId'?'RequestID':null; return initialism&&o[initialism]!==undefined?o[initialism]:undefined; }
  function normalizeObject(o) { return {id:value(o,'id'),type:value(o,'type'),x:value(o,'x'),y:value(o,'y'),width:value(o,'width'),height:value(o,'height'),label:value(o,'label'),state:value(o,'state'),receiver:value(o,'receiver'),params:value(o,'params')||{}}; }
  function normalizePredicate(p) { if (!p) return {}; return {all:(value(p,'all')||[]).map(normalizePredicate),any:(value(p,'any')||[]).map(normalizePredicate),not:value(p,'not')?normalizePredicate(value(p,'not')):null,object:value(p,'object'),agent:value(p,'agent'),state:value(p,'state'),inside:value(p,'inside'),metric:value(p,'metric'),operator:value(p,'operator'),value:value(p,'value')}; }
  function normalizeChallenge(raw) {
    var w=value(raw,'world')||{}, sim=value(raw,'simulation')||{}, inf=value(raw,'inference')||{}, comm=value(raw,'communication')||{}, score=value(raw,'scoring')||{}, objectives=value(raw,'objectives')||{};
    return {id:value(raw,'id'),name:value(raw,'name'),description:value(raw,'description'),world:{columns:value(w,'columns'),rows:value(w,'rows'),cellSize:value(w,'cellSize'),background:value(w,'background'),gridColor:value(w,'gridColor')},agents:(value(raw,'agents')||[]).map(function(a){var p=value(a,'position');return {id:value(a,'id'),name:value(a,'name'),personality:value(a,'personality'),decisionModel:value(a,'decisionModel'),communicationModel:value(a,'communicationModel'),color:value(a,'color'),position:{x:value(p,'x'),y:value(p,'y')},systemPrompt:value(a,'systemPrompt'),abilities:value(a,'abilities')||[],initialEnergy:value(a,'initialEnergy')||0,maxEnergy:value(a,'maxEnergy')||0};}),objects:(value(raw,'objects')||[]).map(normalizeObject),actions:value(raw,'actions')||[],simulation:{maxTurns:value(sim,'maxTurns'),turnOrder:value(sim,'turnOrder'),turnDelayMs:value(sim,'turnDelayMs'),invalidAction:value(sim,'invalidAction'),agentsBlockMovement:value(sim,'agentsBlockMovement')},inference:{communicationMaxTokens:value(inf,'communicationMaxTokens'),communicationTemperature:value(inf,'communicationTemperature'),timeoutMs:value(inf,'timeoutMs'),historyTurns:value(inf,'historyTurns')},observation:value(raw,'observation')||{},communication:{enabled:value(comm,'enabled'),maxMessageLength:value(comm,'maxMessageLength'),historyLimit:value(comm,'historyLimit'),bubbleDurationMs:value(comm,'bubbleDurationMs')},events:(value(raw,'events')||[]).map(function(e){return {id:value(e,'id'),once:value(e,'once'),when:normalizePredicate(value(e,'when')),then:value(e,'then')||[]};}),objectives:{success:normalizePredicate(value(objectives,'success')),failure:normalizePredicate(value(objectives,'failure'))},scoring:{initial:value(score,'initial'),perTurn:value(score,'perTurn'),perCollision:value(score,'perCollision'),perInvalidAction:value(score,'perInvalidAction'),perMessage:value(score,'perMessage'),onSuccess:value(score,'onSuccess')},mechanics:value(raw,'mechanics')||{},visibilityRadius:value(raw,'visibilityRadius')||0,communicationRange:value(raw,'communicationRange')||0};
  }
  function normalizeAssignment(raw) { return {agentId:value(raw,'agentId'),decisionModel:value(raw,'decisionModel'),decisionUIName:value(raw,'decisionUIName'),communicationModel:value(raw,'communicationModel'),communicationUIName:value(raw,'communicationUIName')}; }
  function selectedChallenge() { return boot.challenges.filter(function (c) { return c.id === boot.challengeId; })[0] || boot.challenges[0]; }
  function agent() { var cfg=challenge.agents[state.activeAgent], live=state.agents.filter(function(x){return x.id===cfg.id;})[0]||{}; return Object.assign({},cfg,live); }
  function assignment(id) { var configured=boot.assignments&&boot.assignments[id], configuredAgent=challenge.agents.filter(function(a){return a.id===id;})[0]||{}; return configured||{agentId:id,decisionModel:configuredAgent.decisionModel,decisionUIName:configuredAgent.decisionModel,communicationModel:configuredAgent.communicationModel,communicationUIName:configuredAgent.communicationModel}; }
  function draw() {
    var w = challenge.world.columns * challenge.world.cellSize, h = challenge.world.rows * challenge.world.cellSize;
    canvas.width = w; canvas.height = h; ctx.fillStyle = challenge.world.background; ctx.fillRect(0, 0, w, h);
    ctx.strokeStyle = challenge.world.gridColor; ctx.lineWidth = 1;
    for (var x=0;x<=challenge.world.columns;x++){ctx.beginPath();ctx.moveTo(x*challenge.world.cellSize,0);ctx.lineTo(x*challenge.world.cellSize,h);ctx.stroke();}
    for (var y=0;y<=challenge.world.rows;y++){ctx.beginPath();ctx.moveTo(0,y*challenge.world.cellSize);ctx.lineTo(w,y*challenge.world.cellSize);ctx.stroke();}
    state.agents.forEach(function(a,i){var cfg=challenge.agents[i],trail=paths[a.id]||[];if(trail.length<2)return;ctx.strokeStyle=cfg.color;ctx.globalAlpha=.42;ctx.lineWidth=Math.max(4,challenge.world.cellSize*.12);ctx.beginPath();trail.forEach(function(p,j){var px=(p.x+.5)*challenge.world.cellSize,py=(p.y+.5)*challenge.world.cellSize;if(j===0)ctx.moveTo(px,py);else ctx.lineTo(px,py);});ctx.stroke();ctx.globalAlpha=1;});
    challenge.objects.forEach(function(o){var x=o.x*challenge.world.cellSize,y=o.y*challenge.world.cellSize,ow=(o.width||1)*challenge.world.cellSize,oh=(o.height||1)*challenge.world.cellSize;
      ctx.fillStyle=o.type==='wall'?'#475569':o.type==='door'?(state.doors[o.id]==='open'?'#22c55e':'#ef4444'):o.type==='goal-zone'?'#312e81':(state.agents.some(function(a){return a.x>=o.x&&a.y>=o.y&&a.x<o.x+(o.width||1)&&a.y<o.y+(o.height||1);})?'#16a34a':'#854d0e');
      ctx.fillRect(x+2,y+2,ow-4,oh-4);ctx.fillStyle='#f8fafc';ctx.font='14px system-ui';ctx.fillText(o.label||o.id,x+6,y+18);});
    state.agents.forEach(function(a,i){var cfg=challenge.agents[i],cx=(a.x+.5)*challenge.world.cellSize,cy=(a.y+.5)*challenge.world.cellSize;ctx.fillStyle=cfg.color;ctx.beginPath();ctx.arc(cx,cy,challenge.world.cellSize*.28,0,Math.PI*2);ctx.fill();ctx.fillStyle='#0f172a';ctx.font='bold 18px system-ui';ctx.textAlign='center';ctx.fillText(cfg.name.slice(0,1),cx,cy+6);ctx.fillStyle='#f8fafc';ctx.font='bold 13px system-ui';ctx.fillText(cfg.name,cx,cy-challenge.world.cellSize*.34);ctx.textAlign='start';});
    var latest={};state.messages.forEach(function(m){latest[m.speakerId]=m;});Object.keys(latest).forEach(function(id){if((bubbleExpiry[id]||0)<=Date.now())return;var m=latest[id],a=state.agents.filter(function(x){return x.id===id;})[0];if(!a)return;var bx=a.x*challenge.world.cellSize+4,by=a.y*challenge.world.cellSize+4,bw=Math.min(challenge.world.cellSize*3,w-bx-4),text=m.text;ctx.font='13px system-ui';var words=text.split(/\s+/),lines=[''];words.forEach(function(word){var test=lines[lines.length-1]?lines[lines.length-1]+' '+word:word;if(ctx.measureText(test).width>bw-16)lines.push(word);else lines[lines.length-1]=test;});var bh=lines.length*16+14;if(by-bh<4)by=(a.y+1)*challenge.world.cellSize+4;ctx.fillStyle='#f8fafc';ctx.strokeStyle='#334155';ctx.fillRect(bx,by-bh,bw,bh);ctx.strokeRect(bx,by-bh,bw,bh);ctx.fillStyle='#0f172a';lines.forEach(function(line,i){ctx.fillText(line,bx+8,by-bh+17+i*16);});});
  }
  function stateText(a) {
    var positions=state.agents.map(function(x){return x.id+' at ('+x.x+','+x.y+')';}).join('; '), recent=state.actionLog.slice(-8).map(function(x){return 'turn '+x.turn+' '+x.agentId+' '+x.action+' => '+x.outcome;}).join('; '), objects=challenge.objects.map(function(o){var current=o.type==='door'?state.doors[o.id]:o.type==='pressure-plate'?(state.agents.some(function(x){return x.x>=o.x&&x.y>=o.y&&x.x<o.x+(o.width||1)&&x.y<o.y+(o.height||1);})?'active':'inactive'):o.type;return o.id+' '+o.type+' at ('+o.x+','+o.y+') size '+(o.width||1)+'x'+(o.height||1)+' state '+current;}).join('; '), rows=[];
    for(var y=0;y<challenge.world.rows;y++){var cells=[];for(var x=0;x<challenge.world.columns;x++){var cell='.';challenge.objects.forEach(function(o){if(x>=o.x&&y>=o.y&&x<o.x+(o.width||1)&&y<o.y+(o.height||1)){cell=o.type==='wall'?'#':o.type==='door'?(state.doors[o.id]==='open'?'O':'D'):o.type==='pressure-plate'?'P':o.type==='goal-zone'?'E':cell;}});state.agents.forEach(function(agent){if(agent.x===x&&agent.y===y)cell=agent.id.toUpperCase();});cells.push(cell);}rows.push(y+': '+cells.join(' '));}
    var plateStates=challenge.objects.filter(function(o){return o.type==='pressure-plate';}).map(function(o){var active=state.agents.some(function(x){return x.x>=o.x&&x.y>=o.y&&x.x<o.x+(o.width||1)&&x.y<o.y+(o.height||1);});return o.id+'='+(active?'active':'inactive');}).join(', ')||'(none)';
    var plan=movementPlan(a), target=plan&&plan.target, gateOpen=state.firedEvents.indexOf('open-gate')>=0;
    return 'Challenge: '+challenge.name+'\nChallenge instructions: '+challenge.description+'\nTurn: '+(state.turn+1)+' of '+challenge.simulation.maxTurns+'; revision '+state.revision+'; active agent '+a.id+' ('+a.name+')\nStatus: '+state.status+'; score '+state.score+'; collisions '+state.collisions+'; invalid actions '+state.invalidActions+'; messages '+state.messages.length+'\nYou: '+a.name+' ('+a.id+')\nPositions: '+positions+'\nBoard grid (origin top-left; x increases right, y increases down; .=empty, #=wall, D=closed door, O=open door, P=pressure plate, E=exit, A/B=agents):\n'+rows.join('\n')+'\nCoordinate rules: up decreases y; down increases y; left decreases x; right increases x; each move changes one cell.\nAllowed actions: '+challenge.actions.join(', ')+'\nObjects and states: '+objects+'\nPressure plates: '+plateStates+'\nFired events: '+(state.firedEvents.join(', ')||'(none)')+'\nObjective: '+(gateOpen?'the gate is open; move toward the exit and do not return to a pressure plate':'activate both assigned pressure plates, open the gate, then reach the exit')+'.\nStrategic target for '+a.name+': '+(target?target.id+' at ('+target.x+','+target.y+')':'hold position and coordinate')+'\nDeterministic route guidance: '+(plan&&plan.action?'the next move that advances toward the target is '+plan.action+'; do not choose a move that increases distance or reverses this route':'no movement is required until the shared objective changes')+'\nRecent action outcomes: '+(recent||'(none)')+'\nRecent messages: '+(state.messages.slice(-8).map(function(m){return m.speakerId+' turn '+m.turn+': '+m.text;}).join(' | ')||'(none)')+'\nIf your last movement was a collision, choose a different action or wait; do not repeat the blocked move without a changed state.';
  }
  function compactStateText(a) {
    var visible=function(x,y){return !challenge.visibilityRadius||Math.abs(a.x-x)+Math.abs(a.y-y)<=challenge.visibilityRadius;};
    var positions=state.agents.map(function(x){return x.id===a.id||visible(x.x,x.y)?x.id+'('+x.x+','+x.y+')':x.id+'(out of sight)';}).join(' '), objects=challenge.objects.filter(function(o){return o.type!=='wall'&&(visible(o.x,o.y)||insideObject(o,a.x,a.y));}).map(function(o){var current=o.type==='door'?state.doors[o.id]:o.type==='pressure-plate'?(plateIsActive(o)?'active':'inactive'):o.type==='package'?(state.cargo.delivered?'delivered':state.cargo.pickedUpBy?'carried':'available'):o.type;return o.id+'='+current+'@('+o.x+','+o.y+')';}).join(' '), recent=state.actionLog.slice(-3).map(function(x){return x.agentId+':'+x.action+'/'+x.outcome;}).join(' '), messages=state.messages.slice(-3).map(function(m){return m.speakerId+':'+m.text;}).join(' | '), plan=movementPlan(a), target=plan&&plan.target;
    return challenge.name+'. Turn '+(state.turn+1)+'/'+challenge.simulation.maxTurns+'. You are '+a.name+' ('+a.id+'). Visibility radius '+(challenge.visibilityRadius||'unlimited')+'. Positions '+positions+'. Objects '+objects+'. Gate event '+(state.firedEvents.join(',')||'none')+'. Target '+(target?target.id+'@('+target.x+','+target.y+')':'hold')+'; planned action '+(plan&&plan.action||'wait')+'. Recent actions '+(recent||'none')+'. Recent conversation '+(messages||'none')+'. Choose one allowed movement and coordinate only if something changed.';
  }
  function insideObject(o,x,y) { return x>=o.x&&y>=o.y&&x<o.x+(o.width||1)&&y<o.y+(o.height||1); }
  function inCommunicationRange(a,teammate) { return !challenge.communicationRange||Math.abs(a.x-teammate.x)+Math.abs(a.y-teammate.y)<=challenge.communicationRange; }
  function solidAt(x,y) {
    return challenge.objects.some(function(o){return (o.type==='wall'||(o.type==='door'&&state.doors[o.id]!=='open'))&&insideObject(o,x,y);});
  }
  function plateIsActive(o) { return state.agents.some(function(x){return insideObject(o,x.x,x.y);}); }
  function movementPlan(a) {
    var plates=challenge.objects.filter(function(o){return o.type==='pressure-plate';}), door=challenge.objects.filter(function(o){return o.type==='door';})[0], gateOpen=state.firedEvents.indexOf('open-gate')>=0||(!door||state.doors[door.id]==='open');
    var parcel=challenge.objects.filter(function(o){return o.type==='package';})[0], delivery=challenge.objects.filter(function(o){return o.type==='delivery-zone';})[0], carrierId=parcel&&((parcel.params&&parcel.params.carrier)||null);
    if(parcel&&!state.cargo.delivered&&delivery){
      if(parcel.params&&parcel.params.locksReceiver!==false&&a.id===parcel.receiver)return insideObject(delivery,a.x,a.y)?{target:delivery,action:'wait'}:routeTo(a,delivery);
      if(carrierId&&a.id!==carrierId)return {target:delivery,action:'wait'};
      if(state.cargo.pickedUpBy===a.id)return routeTo(a,delivery);
      if(!state.cargo.pickedUpBy)return routeTo(a,parcel);
      return {target:delivery,action:'wait'};
    }
    // Brass Works has a multi-step setup before the gate can open. Keep the
    // route deterministic for the mechanical interactions so a weak model
    // cannot turn the opening move into repeated `use` collisions.
    var amberKey=challenge.objects.filter(function(o){return o.type==='key'&&((o.params&&o.params.key)||o.id)==='amber';})[0];
    if(amberKey&&a.id==='a'&&((state.inventory[a.id]||[]).indexOf('amber')<0))return routeTo(a,amberKey);
    var station=challenge.objects.filter(function(o){return o.type==='ability-station'&&((o.params&&o.params.ability)||'')==='repair';})[0];
    if(station&&a.id==='b'&&!hasAbilityForPlanning(a.id,'repair'))return insideObject(station,a.x,a.y)?{target:station,action:'use'}:routeTo(a,station);
    if(station&&a.id==='b'&&hasAbilityForPlanning(a.id,'repair')&&!gateOpen)return {target:station,action:'wait'};
    var brassSwitch=challenge.objects.filter(function(o){return o.type==='switch'&&o.id==='switch-gate';})[0];
    if(brassSwitch&&a.id==='a'&&!state.switches[brassSwitch.id])return routeTo(a,brassSwitch);
    if(gateOpen) { var openedExit=challenge.objects.filter(function(o){return o.type==='goal-zone';})[0]; if(openedExit) { if(insideObject(openedExit,a.x,a.y))return {target:openedExit,action:'wait'}; var openedExitPlan=routeTo(a,openedExit); if(openedExitPlan.action)return openedExitPlan; if(a.x<5)return {target:openedExit,action:'right'}; if(a.x===5&&a.y<3)return {target:openedExit,action:'down'}; if(a.x===5&&a.y>3)return {target:openedExit,action:'up'}; if(a.x<=8)return {target:openedExit,action:'right'}; if(a.y<3)return {target:openedExit,action:'down'}; if(a.y>3)return {target:openedExit,action:'up'}; } }
    var own=plates.filter(function(o){return o.id==='plate-'+a.id;})[0];
    if(own&&!plateIsActive(own)) return routeTo(a,own);
    if(own&&plateIsActive(own)&&(!door||state.doors[door.id]!=='open')) return {target:own,action:'wait'};
    var allActive=plates.length>0&&plates.every(plateIsActive);
    if(allActive&&(!door||state.doors[door.id]==='open')) { var exit=challenge.objects.filter(function(o){return o.type==='goal-zone';})[0]; if(exit) { var exitPlan=routeTo(a,exit); if(exitPlan.action)return exitPlan; if(a.x<5)return {target:exit,action:'right'}; if(a.x===5&&a.y<3)return {target:exit,action:'down'}; if(a.x===5&&a.y>3)return {target:exit,action:'up'}; if(a.x<=8)return {target:exit,action:'right'}; if(a.y<3)return {target:exit,action:'down'}; if(a.y>3)return {target:exit,action:'up'}; } }
    return null;
  }
  function hasAbilityForPlanning(agentId, ability) {
    return !!(state.abilities[agentId]&&state.abilities[agentId][ability]);
  }
  function routeTo(a,target) {
    var q=[{x:a.x,y:a.y,first:null}], seen={}; seen[a.x+','+a.y]=true;
    while(q.length) { var n=q.shift(); if(n.x>=target.x&&n.y>=target.y&&n.x<target.x+(target.width||1)&&n.y<target.y+(target.height||1))return {target:target,action:n.first};
      [[1,0,'right'],[-1,0,'left'],[0,1,'down'],[0,-1,'up']].forEach(function(step){var x=n.x+step[0],y=n.y+step[1],key=x+','+y;if(x<0||y<0||x>=challenge.world.columns||y>=challenge.world.rows||seen[key]||solidAt(x,y)||state.agents.some(function(other){return other.id!==a.id&&other.x===x&&other.y===y;}))return;seen[key]=true;q.push({x:x,y:y,first:n.first||step[2]});});
    }
    return {target:target,action:null};
  }
  function coordinationFallback(a, teammateUI, action) {
    var plan=movementPlan(a), target=plan&&plan.target;
    if(target) { if(target.id==='exit') return teammateUI+', the gate is open. I am moving '+action+' toward the exit at ('+target.x+','+target.y+'). Please move toward the exit too so we can finish together.'; return teammateUI+', I am moving '+action+' toward '+target.id+' at ('+target.x+','+target.y+'). Please continue toward your assigned plate so we can open the gate.'; }
    var gate=challenge.objects.filter(function(o){return o.type==='door'&&o.id==='gate';})[0], gateOpen=gate&&state.doors[gate.id]==='open';
    if(gateOpen) return teammateUI+', both pressure plates are active and the gate is open. I am moving toward the exit; please follow me across the gate.';
    return teammateUI+', both pressure plates are active. I am holding position while we coordinate the gate, then we should move together toward the exit.';
  }
  function repetitiveCommunication(text, action) {
    var words=(text.toLowerCase().match(/[a-z0-9']+/g)||[]), counts={}, maxRun=1, run=1;
    words.forEach(function(word,i){counts[word]=(counts[word]||0)+1;if(i>0&&word===words[i-1])run++;else run=1;if(run>maxRun)maxRun=run;});
    var unique=Object.keys(counts).length, actionCount=action?words.filter(function(word){return word===action.toLowerCase();}).length:0;
    return maxRun>=4||actionCount>=4||(words.length>=14&&unique/words.length<0.45);
  }
  function speechFingerprint(text) {
    return (text||'').toLowerCase().replace(/^[a-z]+\s*[,:-]\s*/,'').replace(/\s+/g,' ').trim();
  }
  function recentlySaid(text) {
    var fingerprint=speechFingerprint(text);
    return !!fingerprint&&state.messages.slice(-6).some(function(m){return speechFingerprint(m.text)===fingerprint;});
  }
  function stableWaitingState(a, action) {
    if(action!=='wait')return false;
    var live=state.agents.filter(function(x){return x.id===a.id;})[0]||{}, exit=challenge.objects.filter(function(o){return o.type==='goal-zone';})[0];
    if(exit&&insideObject(exit,live.x,live.y))return true;
    var gate=challenge.objects.filter(function(o){return o.type==='door'&&o.id==='gate';})[0], own=challenge.objects.filter(function(o){return o.type==='pressure-plate'&&o.id==='plate-'+a.id;})[0];
    return !!(gate&&state.doors[gate.id]!=='open'&&own&&plateIsActive(own));
  }
  function waitingMessageDue(a) {
    var prior=state.messages.slice().reverse().filter(function(m){return m.speakerId===a.id;})[0];
    return !prior||state.turn-prior.turn>=3;
  }
  function options() { var out=[];challenge.actions.forEach(function(a){out.push({id:a+':silent',description:'Perform '+a+' without speaking'});if(challenge.communication.enabled)out.push({id:a+':speak',description:'Perform '+a+' and send a useful message to the teammate'});});return out; }
  function pause(ms){return new Promise(function(resolve){setTimeout(resolve,ms);});}
  function scheduleBubbleExpiry(agentId) { var duration=challenge.communication.bubbleDurationMs||2000; bubbleExpiry[agentId]=Date.now()+duration; setTimeout(draw,duration+20); }
  function observationPNG() { var maxWidth=256, scale=Math.min(1,maxWidth/canvas.width), out=document.createElement('canvas'); out.width=Math.max(1,Math.round(canvas.width*scale)); out.height=Math.max(1,Math.round(canvas.height*scale)); var outCtx=out.getContext('2d'); outCtx.drawImage(canvas,0,0,out.width,out.height); return out.toDataURL('image/png'); }
  async function turn() {
    var a=agent(), asn=assignment(a.id), plan=movementPlan(a), image=state.turn===0&&!challenge.visibilityRadius?observationPNG():null, prompt=state.turn===0&&!challenge.visibilityRadius?stateText(a):compactStateText(a), useDecision=!plan||!plan.action||state.turn===0||state.turn%8===0;
    logContext.turn=state.turn+1; logContext.model=asn.decisionUIName||asn.decisionModel;
    setStatus('Turn '+(state.turn+1)+': '+a.name+' deciding'); setRuntimeState('loading','decision',asn.decisionModel);
    say('model lifecycle','Model loading ['+asn.decisionModel+']',logContext.turn,asn.decisionUIName||asn.decisionModel);
    say('model input','Decision state description sent:\n'+prompt);
    say('model input','Text state, agent identity, allowed options, recent messages'+(image?' and current PNG screenshot':''));
    var selected, parts, action, message='', decision;
    if(useDecision) {
      say('inference','System-1 decision running for '+a.name); setRuntimeState('inference','decision',asn.decisionModel);
      decision=await sdk.decide({agentId:a.id,role:'decision',model:asn.decisionModel,sessionId:state.runId+':'+a.id+':decision',systemPrompt:a.systemPrompt,userPrompt:prompt,images:image?[image]:[],options:options(),timeoutMs:challenge.inference.timeoutMs});
      await refreshRuntime();
      logTiming('Decision',decision);
      say('model lifecycle','Model loaded ['+asn.decisionModel+'] (load '+(decision.timing&&decision.timing.modelLoadMs||0)+'ms)',logContext.turn,asn.decisionUIName||asn.decisionModel);
      if(decision.modelOutput) say('model output','Decision model output: '+decision.modelOutput,logContext.turn,asn.decisionUIName||asn.decisionModel);
      selected=decision.selectedOptionId||'wait:silent';
    } else {
      selected=plan.action+':silent';
      say('simulation','Using deterministic route step '+selected+'; decision model checkpoint not needed',logContext.turn,asn.decisionUIName||asn.decisionModel);
    }
    parts=selected.split(':'); action=parts[0];
    if(plan&&plan.action&&action!==plan.action) { say('simulation','Safety correction: '+a.name+' selected '+action+' but the target '+plan.target.id+' requires '+plan.action+' from the current cell; committing '+plan.action,logContext.turn,logContext.model); action=plan.action; selected=action+':'+(parts[1]||'silent'); parts=selected.split(':'); }
    say('model output',a.name+' decision: '+selected,logContext.turn,asn.decisionUIName||asn.decisionModel);
    var teammatePosition=state.agents[(state.activeAgent+1)%2], chance=Number(boot.percentCommunicationChance)||0, stableWaiting=stableWaitingState(a,action), waitingDue=!stableWaiting||waitingMessageDue(a), shouldCommunicate=inCommunicationRange(a,teammatePosition)&&waitingDue&&(parts[1]==='speak'||Math.random()<chance);
    if(stableWaiting&&!waitingDue)say('conversation',a.name+' is still waiting; allowing the teammate time to respond',logContext.turn,asn.communicationUIName||asn.communicationModel);
    if(shouldCommunicate) {
      logContext.model=asn.communicationUIName||asn.communicationModel;
      say('status','Communication attempt: '+Math.round(chance*100)+'% configured chance'+(parts[1]==='speak'?' (decision requested speaking)':''));
      say('model lifecycle','Model loading ['+asn.communicationModel+']',logContext.turn,asn.communicationUIName||asn.communicationModel); setRuntimeState('loading','communication',asn.communicationModel);
      say('model input','Compact text state, selected action, and recent conversation',logContext.turn,asn.communicationUIName||asn.communicationModel);
      say('inference','Communication running for '+a.name,logContext.turn,asn.communicationUIName||asn.communicationModel); setRuntimeState('inference','communication',asn.communicationModel);
      var teammate=challenge.agents[(state.activeAgent+1)%2], teammateAssignment=assignment(teammate.id), teammateUI=teammateAssignment.communicationUIName||teammateAssignment.communicationModel||teammate.name, speakerUI=asn.communicationUIName||asn.communicationModel||a.name, teammateState=state.agents.filter(function(x){return x.id===teammate.id;})[0], teammatePlan=movementPlan(teammateState), teammateAction=teammatePlan&&teammatePlan.action==='wait'?'hold position':teammatePlan&&teammatePlan.action?'move '+teammatePlan.action+' toward '+teammatePlan.target.id+' at ('+teammatePlan.target.x+','+teammatePlan.target.y+')':'hold position until the board state changes', teammateGuidance=teammateUI+' is best served by '+teammateAction;
      var priorMessages=state.messages.filter(function(m){return m.speakerId===teammate.id;}), latestTeammate=priorMessages.length?priorMessages[priorMessages.length-1]:null, conversationCue=latestTeammate?'Your teammate just said: "'+latestTeammate.text+'" Respond to that update directly; acknowledge it or build on it before adding anything new.':'This is the first exchange, so briefly introduce your immediate plan and invite a useful confirmation.';
      var waitingCue=stableWaiting?'You are currently waiting at a safe objective. It is fine to make a brief, human check-in about waiting or ask where your teammate is, such as "I have been waiting here—where are you?" Do not invent progress or repeat the same check-in verbatim.':'You are actively moving, so connect your update to the route or obstacle you just encountered.';
      var communicationPrompt='You are '+speakerUI+'. Your personality: '+(a.personality||'be friendly, thoughtful, and collaborative')+'. Address your teammate by the exact UI name "'+teammateUI+'". You are in an ongoing human conversation, not writing a status report. '+conversationCue+' Your selected movement is '+action+', and '+teammateGuidance+'. '+waitingCue+' '+(state.firedEvents.indexOf('open-gate')>=0?'The gate is open now, so focus on getting both people into the exit and do not send anyone back to a calibration plate.':'The gate is still closed, so explain only the next useful step in the shared calibration plan.')+' Give one or two short, natural sentences with a clear cause-and-effect connection: say what you noticed, what you are doing because of it, and—only if useful—what you hope your teammate will do next. Use names, coordinates, or landmarks only when they help. Avoid repeating the previous message, mechanically reciting the route, or saying "move wait". Make suggestions as a teammate rather than barking commands. Return one concise, human-like coordination message only; do not output a list, JSON, a speaker prefix, a bare action, or filler.';
      say('model input','Communication state description sent:\n'+prompt+'\n'+communicationPrompt,logContext.turn,asn.communicationUIName||asn.communicationModel);
      var strictCommunication=parts[1]==='speak', attempts=strictCommunication?2:1;
      for(var attempt=1;attempt<=attempts&&!message;attempt++) {
        if(attempt>1)say('inference','Communication retry '+attempt+'/'+attempts+' for '+a.name);
        var spoken=await sdk.infer({agentId:a.id,role:'communication',model:asn.communicationModel,sessionId:state.runId+':'+a.id+':communication:'+attempt,systemPrompt:a.systemPrompt,userPrompt:prompt+'\n'+communicationPrompt+'\nThis is attempt '+attempt+'. Return a brief useful message if one is warranted; do not pad or repeat yourself.',images:[],maxTokens:challenge.inference.communicationMaxTokens,temperature:challenge.inference.communicationTemperature,timeoutMs:challenge.inference.timeoutMs});
        await refreshRuntime();
        logTiming('Communication',spoken);
        say('model lifecycle','Model loaded ['+asn.communicationModel+'] (load '+(spoken.timing&&spoken.timing.modelLoadMs||0)+'ms)',logContext.turn,asn.communicationModel);
        var candidate=(spoken.content||'').trim().replace(new RegExp('^'+speakerUI.replace(/[.*+?^${}()|[\\]\\]/g,'\\$&')+'\\s*[:,-]\\s*','i'),'').trim();
        var words=candidate?candidate.split(/\s+/).filter(Boolean):[];
        if(/\bmove\s+wait\b/i.test(candidate)){say('model output',a.name+' communication rejected: awkward movement phrase',logContext.turn,asn.communicationUIName||asn.communicationModel);continue;}
        if(/^(wait|silent|\(silent\)|none|n\/a)[.!\s]*$/i.test(candidate)||words.length<4||new RegExp('^'+action+'[.!?\\s]*$','i').test(candidate.replace(new RegExp('^'+teammateUI+'[, :] *','i'),'').trim())){say('model output',a.name+' communication rejected: not a complete coordination message',logContext.turn,asn.communicationUIName||asn.communicationModel);continue;}
        if(state.firedEvents.indexOf('open-gate')>=0&&/(plate-a|plate-b|pressure plate)/i.test(candidate)){say('model output',a.name+' communication rejected: stale pressure-plate instruction after gate opened',logContext.turn,asn.communicationUIName||asn.communicationModel);continue;}
        message=candidate;
        if(message&&message.toLowerCase().indexOf(teammateUI.toLowerCase())<0){message=teammateUI+', '+message;}
        if(recentlySaid(message)||message.length>challenge.communication.maxMessageLength){say('model output',a.name+' communication rejected: duplicate or overlong message',logContext.turn,asn.communicationUIName||asn.communicationModel);message='';continue;}
      }
      if(!message&&strictCommunication) { var fallback=coordinationFallback(a,teammateUI,action); if(!recentlySaid(fallback))message=fallback; say('conversation',a.name+(message?' communication fallback used after '+attempts+' unusable responses':' has no new message after '+attempts+' unusable responses'),logContext.turn,asn.communicationUIName||asn.communicationModel); }
      say('conversation',a.name+' message: '+(message||'(silent)'),logContext.turn,asn.communicationUIName||asn.communicationModel); recordSpeech(a.id,state.turn+1,message||'(silent)');
    } else {
      say('conversation',a.name+' communication: (silent)',logContext.turn,asn.communicationUIName||asn.communicationModel); recordSpeech(a.id,state.turn+1,'(silent)');
    }
    state=PlaygroundEngine.applyTurn(state,a.id,{action:action,message:message},challenge); var moved=state.agents.filter(function(x){return x.id===a.id;})[0]; paths[a.id].push({x:moved.x,y:moved.y}); if(message)scheduleBubbleExpiry(a.id); draw();
    say('simulation','Committed '+a.name+' '+state.actionLog[state.actionLog.length-1].outcome+'; score '+state.score,logContext.turn,logContext.model); setRuntimeState('idle', 'idle', runtime.model); await refreshRuntime();
  }
  async function run() {
    if(running)return; running=true;start.disabled=true;setRuntimeState('idle','idle','-');state=PlaygroundEngine.createState(challenge);state.status='running';paths={};bubbleExpiry={};state.agents.forEach(function(a){paths[a.id]=[{x:a.x,y:a.y}];});draw();say('status','Challenge started: '+challenge.name,0,'-');
    while(running&&state.status==='running') { try { await turn(); } catch(e) { running=false; setRuntimeState('error', 'error', '-'); setStatus('Stopped: '+(e.message||e)); break; } if(state.status==='running') await pause(challenge.simulation.turnDelayMs||0); }
    if(state.status==='succeeded')setStatus('Challenge succeeded in '+state.turn+' turns.');else if(state.status==='failed')setStatus('Challenge failed after '+state.turn+' turns.');running=false;start.disabled=false;
  }
    fetch('/api/v1/playground/bootstrap').then(function(r){return r.json();}).then(function(b){boot=b;boot.challenges=(b.challenges||[]).map(normalizeChallenge);boot.assignments=boot.assignments||{};Object.keys(boot.assignments).forEach(function(id){boot.assignments[id]=normalizeAssignment(boot.assignments[id]);});challenge=selectedChallenge();if(!challenge||!challenge.inference){throw new Error('bootstrap challenge is missing inference settings');}challenge.agents.forEach(function(a){if(!boot.assignments[a.id])boot.assignments[a.id]={agentId:a.id,decisionModel:a.decisionModel,decisionUIName:a.decisionModel,communicationModel:a.communicationModel,communicationUIName:a.communicationModel};});speechLog.textContent='';sdk=new Induction({token:b.runToken,timeoutMs:challenge.inference.timeoutMs});document.getElementById('challenge-name').textContent=challenge.name;document.getElementById('challenge-description').textContent=challenge.description;state=PlaygroundEngine.createState(challenge);draw();setStatus('Ready: '+challenge.name);renderRuntimeState();fitConversationPane();refreshRuntime();start.addEventListener('click',run);}).catch(function(e){setStatus('Bootstrap failed: '+e.message);});
})();
