(function (root) {
  'use strict';
  function clone(x) { return JSON.parse(JSON.stringify(x)); }
  function objectAt(c, x, y) {
    return c.objects.filter(function(o) { var w=o.width||1,h=o.height||1; return x>=o.x&&y>=o.y&&x<o.x+w&&y<o.y+h; });
  }
  function createState(config) {
    var agents=config.agents.map(function(a){return {id:a.id,x:a.position.x,y:a.position.y};});
    var doors={}; config.objects.forEach(function(o){if(o.type==='door')doors[o.id]=o.state||'closed';});
    var energy={},inventory={},abilities={};config.agents.forEach(function(a){energy[a.id]=a.initialEnergy||0;inventory[a.id]=[];abilities[a.id]={};});
    return {runId:(root.crypto&&typeof root.crypto.randomUUID==='function'?root.crypto.randomUUID():'run-'+Date.now()+'-'+Math.random().toString(36).slice(2)),revision:0,turn:0,activeAgent:0,status:'ready',agents:agents,doors:doors,energy:energy,inventory:inventory,abilities:abilities,switches:{},cargo:{pickedUpBy:null,delivered:false,pickedUpTurn:null},firedEvents:[],messages:[],score:config.scoring.initial||0,collisions:0,invalidActions:0,actionLog:[]};
  }
  function inside(o,a){return a.x>=o.x&&a.y>=o.y&&a.x<o.x+(o.width||1)&&a.y<o.y+(o.height||1);}
  function plateActive(state,o){return state.agents.some(function(a){return inside(o,a);});}
  function param(o,key,fallback){return o&&o.params&&o.params[key]!==undefined?o.params[key]:fallback;}
  function hasKey(state,agentId,key){return !!key&&((state.inventory[agentId]||[]).indexOf(key)>=0);}
  function hasAbility(state,agentId,ability){return !!ability&&!!(state.abilities[agentId]&&state.abilities[agentId][ability]);}
  function agentConfig(c,id){return c.agents.filter(function(a){return a.id===id;})[0]||{};}
  function isSolid(c,state,x,y,agentId) {
    return c.objects.some(function(o){return o.type==='wall'&&inside(o,{x:x,y:y});}) ||
      c.objects.some(function(o){return o.type==='door'&&state.doors[o.id]!=='open'&&inside(o,{x:x,y:y});}) ||
      c.objects.some(function(o){return o.type==='lock'&&inside(o,{x:x,y:y})&&!hasKey(state,agentId,param(o,'key',''))&&!hasAbility(state,agentId,param(o,'ability',''));}) ||
      c.objects.some(function(o){return o.type==='crate'&&inside(o,{x:x,y:y});});
  }
  function validateAction(state, agentId, action, config) {
    if(config.actions.indexOf(action.action)<0)return {valid:false,reason:'invalid-action'};
    if(typeof action.message!=='string'||action.message.length>(config.communication.maxMessageLength||0))return {valid:false,reason:'invalid-message'};
    var a=state.agents.filter(function(x){return x.id===agentId;})[0], p={x:a.x,y:a.y};
    if(action.action==='up')p.y--; if(action.action==='down')p.y++; if(action.action==='left')p.x--; if(action.action==='right')p.x++;
    if(action.action!=='wait' && (p.x<0||p.y<0||p.x>=config.world.columns||p.y>=config.world.rows))return {valid:true,collision:true,reason:'boundary'};
    var targetCrate=config.objects.filter(function(o){return o.type==='crate'&&inside(o,p);})[0];
    if(action.action!=='wait' && !targetCrate && isSolid(config,state,p.x,p.y,agentId))return {valid:true,collision:true,reason:'solid'};
    if(action.action==='use'){
      var stations=config.objects.filter(function(o){return o.type==='ability-station'&&inside(o,a);});
      var ability=stations[0]&&param(stations[0],'ability','');
      if(!ability||agentConfig(config,agentId).abilities.indexOf(ability)<0)return {valid:true,collision:true,reason:'ability-unavailable'};
      return {valid:true,collision:false,ability:ability};
    }
    if(action.action!=='wait'&&config.simulation.agentsBlockMovement&&state.agents.some(function(x){return x.id!==agentId&&x.x===p.x&&x.y===p.y;}))return {valid:true,collision:true,reason:'agent'};
    var parcel=config.objects.filter(function(o){return o.type==='package';})[0];
    if(action.action!=='wait'&&parcel&&param(parcel,'locksReceiver',true)&&parcel.receiver===agentId&&!state.cargo.delivered)return {valid:true,collision:true,reason:'awaiting-delivery'};
    if(action.action!=='wait'&&agentConfig(config,agentId).maxEnergy>0&&state.energy[agentId]<=0)return {valid:true,collision:true,reason:'out-of-energy'};
    var crate=config.objects.filter(function(o){return o.type==='crate'&&inside(o,p);})[0], push=null;
    if(crate){var dx=p.x-a.x,dy=p.y-a.y,cx=crate.x+dx,cy=crate.y+dy;if(cx<0||cy<0||cx>=config.world.columns||cy>=config.world.rows||isSolid(config,state,cx,cy,agentId)||state.agents.some(function(x){return x.id!==agentId&&x.x===cx&&x.y===cy;}))return {valid:true,collision:true,reason:'crate'};push={id:crate.id,x:cx,y:cy};}
    return {valid:true,collision:false,position:p,push:push};
  }
  function predicate(p,state,c) {
    if(p.all&&p.all.length)return p.all.every(function(x){return predicate(x,state,c);});
    if(p.any&&p.any.length)return p.any.some(function(x){return predicate(x,state,c);});
    if(p.not)return !predicate(p.not,state,c);
    if(p.object){var o=c.objects.filter(function(x){return x.id===p.object;})[0]; if(!o)return false; return o.type==='door'?state.doors[o.id]===p.state:o.type==='pressure-plate'?plateActive(state,o)=== (p.state==='active'):o.type==='package'?(p.state==='delivered'&&state.cargo.delivered):false;}
    if(p.agent&&p.inside){var a=state.agents.filter(function(x){return x.id===p.agent;})[0],o2=c.objects.filter(function(x){return x.id===p.inside;})[0];return !!a&&!!o2&&inside(o2,a);}
    if(p.metric){var v={turns:state.turn,collisions:state.collisions,invalidActions:state.invalidActions,messages:state.messages.length,score:state.score}[p.metric]; return ({eq:v===p.value,ne:v!==p.value,lt:v<p.value,lte:v<=p.value,gt:v>p.value,gte:v>=p.value})[p.operator]||false;}
    return false;
  }
  function updateCargo(state,c) {
    var parcel=c.objects.filter(function(o){return o.type==='package';})[0], zone=c.objects.filter(function(o){return o.type==='delivery-zone';})[0];
    if(!parcel||!zone||state.cargo.delivered)return;
    if(!state.cargo.pickedUpBy){var carrier=state.agents.filter(function(a){return inside(parcel,a);})[0];if(carrier){state.cargo.pickedUpBy=carrier.id;state.cargo.pickedUpTurn=state.turn;}}
    if(state.cargo.pickedUpBy){var carrier=state.agents.filter(function(a){return a.id===state.cargo.pickedUpBy;})[0], receiver=state.agents.filter(function(a){return a.id===parcel.receiver;})[0];if(carrier&&receiver&&inside(zone,carrier)&&inside(zone,receiver))state.cargo.delivered=true;}
  }
  function collectKeysAndStations(state,c,agentId){
    var a=state.agents.filter(function(x){return x.id===agentId;})[0];
    c.objects.filter(function(o){return o.type==='key'&&inside(o,a);}).forEach(function(o){var key=param(o,'key',o.id);if(state.inventory[agentId].indexOf(key)<0)state.inventory[agentId].push(key);});
    c.objects.filter(function(o){return o.type==='switch'&&inside(o,a)&&!state.switches[o.id];}).forEach(function(o){var target=param(o,'target','');if(target&&state.doors[target]!==undefined){state.doors[target]=state.doors[target]==='open'?'closed':'open';state.switches[o.id]=true;}});
    c.objects.filter(function(o){return o.type==='recharge'&&inside(o,a);}).forEach(function(o){var amount=Number(param(o,'amount',agentConfig(c,agentId).maxEnergy||0));state.energy[agentId]=Math.min(agentConfig(c,agentId).maxEnergy||amount,state.energy[agentId]+amount);});
  }
  function moveDynamicTerrain(state,c,agentId,action){
    var a=state.agents.filter(function(x){return x.id===agentId;})[0], dx=action==='right'?1:action==='left'?-1:0, dy=action==='down'?1:action==='up'?-1:0;
    var ice=objectAt(c,a.x,a.y).filter(function(o){return o.type==='ice';})[0];
    if(ice&&dx+dy!==0){var nx=a.x+dx,ny=a.y+dy;while(nx>=0&&ny>=0&&nx<c.world.columns&&ny<c.world.rows&&!isSolid(c,state,nx,ny,agentId)){a.x=nx;a.y=ny;if(!objectAt(c,a.x,a.y).some(function(o){return o.type==='ice';}))break;nx+=dx;ny+=dy;}}
    var belt=objectAt(c,a.x,a.y).filter(function(o){return o.type==='conveyor';})[0];
    if(belt){var dir=param(belt,'direction','right'), bx=dir==='right'?1:dir==='left'?-1:0, by=dir==='down'?1:dir==='up'?-1:0;if(!isSolid(c,state,a.x+bx,a.y+by,agentId)){a.x+=bx;a.y+=by;}}
  }
  function movePatrols(state,c){
    c.objects.filter(function(o){return o.type==='hazard';}).forEach(function(o){var period=Number(param(o,'period',1));if(period<1||state.turn%period!==0)return;var dir=param(o,'direction','right'),dx=dir==='right'?1:dir==='left'?-1:0,dy=dir==='down'?1:dir==='up'?-1:0,nx=o.x+dx,ny=o.y+dy;if(nx<0||ny<0||nx>=c.world.columns||ny>=c.world.rows||c.objects.some(function(x){return x!==o&&(x.type==='wall'||x.type==='door')&&inside(x,{x:nx,y:ny});})){o.params=o.params||{};o.params.direction=dir==='right'?'left':dir==='left'?'right':dir==='down'?'up':'down';return;}o.x=nx;o.y=ny;});
  }
  function applyEvents(state,c) {
    updateCargo(state,c);
    (c.events||[]).forEach(function(e){if(e.once&&state.firedEvents.indexOf(e.id)>=0)return;if(predicate(e.when,state,c)){e.then.forEach(function(x){if(x.action==='set-state'&&state.doors[x.target]!==undefined)state.doors[x.target]=x.value;});state.firedEvents.push(e.id);}});
    var plates=c.objects.filter(function(o){return o.type==='pressure-plate';}), gate=c.objects.filter(function(o){return o.type==='door'&&o.id==='gate';})[0];
    if(gate&&state.doors[gate.id]!=='open'&&plates.length>0&&plates.every(function(o){return plateActive(state,o);})) { state.doors[gate.id]='open'; if(state.firedEvents.indexOf('open-gate')<0)state.firedEvents.push('open-gate'); }
  }
  function applyTurn(state,agentId,action,c) {
    var next=clone(state), check=validateAction(next,agentId,action,c), a=next.agents.filter(function(x){return x.id===agentId;})[0];
    next.turn++; next.revision++; next.score+=c.scoring.perTurn||0;
    if(!check.valid){next.invalidActions++;next.score+=c.scoring.perInvalidAction||0;} else {if(check.collision){next.collisions++;next.score+=c.scoring.perCollision||0;}else if(check.ability){next.abilities[agentId][check.ability]=true;}else if(check.position){a.x=check.position.x;a.y=check.position.y;if(check.push){var pushed=c.objects.filter(function(o){return o.id===check.push.id;})[0];if(pushed){pushed.x=check.push.x;pushed.y=check.push.y;}}if(agentConfig(c,agentId).maxEnergy>0)next.energy[agentId]--;moveDynamicTerrain(next,c,agentId,action);collectKeysAndStations(next,c,agentId);} if(action.message){next.messages.push({speakerId:agentId,text:action.message,turn:next.turn});next.score+=c.scoring.perMessage||0;}}
    movePatrols(next,c); applyEvents(next,c); next.actionLog.push({turn:next.turn,agentId:agentId,action:action.action,message:check.valid?action.message:'',outcome:!check.valid?'invalid':check.collision?'collision':'committed'});
    c.objects.filter(function(o){return o.type==='hazard';}).forEach(function(o){if(next.agents.some(function(x){return inside(o,x);}))next.agents.filter(function(x){return inside(o,x);}).forEach(function(x){x.x=agentConfig(c,x.id).position.x;x.y=agentConfig(c,x.id).position.y;next.collisions++;});});
    var parcel=c.objects.filter(function(o){return o.type==='package';})[0], expiry=parcel&&Number(param(parcel,'expiresTurns',0));if(expiry&&next.cargo.pickedUpTurn&&next.turn-next.cargo.pickedUpTurn>expiry&&!next.cargo.delivered)next.status='failed';
    if(predicate(c.objectives.success,next,c)){next.status='succeeded';next.score+=c.scoring.onSuccess||0;} else if(next.turn>=c.simulation.maxTurns||predicate(c.objectives.failure,next,c))next.status='failed'; else next.activeAgent=(next.activeAgent+1)%next.agents.length;
    return next;
  }
  function snapshot(state,c){var s=clone(state);s.objects=c.objects.map(function(o){var x=clone(o);if(o.type==='door')x.state=state.doors[o.id];if(o.type==='pressure-plate')x.state=plateActive(state,o)?'active':'inactive';if(o.type==='package')x.state=state.cargo.delivered?'delivered':state.cargo.pickedUpBy?'carried':'available';return x;});return s;}
  function replay(config, actions) { var s=createState(config);applyEvents(s,config);actions.forEach(function(x){if(s.status==='running'||s.status==='ready')s=applyTurn(s,x.agentId,x,config);});return s; }
  root.PlaygroundEngine={createState:createState,validateAction:validateAction,applyTurn:applyTurn,evaluatePredicate:predicate,applyEvents:applyEvents,snapshot:snapshot,replay:replay};
})(window);
