import{q as Rt,s as Nt,v as ke,x as pe,y as Pt,z as Ot,C as lt,D as xe,d as D,m as I,E as Ve,G as Q,o as a,c as h,H as N,I as C,b as s,J as k,K as v,_ as ge,L as R,M as Bt,N as E,O as G,P as Mt,f as B,i as M,T as Tt,Q as Et,R as dt,S as Ee,U as ue,V as we,W as ee,X as ye,e as ct,Y as ut,Z as He,$ as It,a0 as At,a1 as Dt,a2 as ce,a3 as Ft,a4 as Ht,a5 as Kt,a6 as Lt,a7 as jt,a8 as Wt,a9 as me,aa as Ke,ab as de,ac as ze,F as te,ad as ft,ae as le,af as Le,ag as Ce,ah as ie,ai as Ut,aj as qt,ak as pt,al as ht,am as Xe,an as Yt,ao as ne,ap as Vt,aq as Ie,ar as Ge,as as mt,at as je,au as Xt,av as We,aw as Gt,ax as Zt,ay as Jt,az as Qt,aA as eo,aB as to,aC as oo,aD as no,aE as ro,aF as io,aG as ao,aH as so,a as lo,aI as vt,u as bt,g as d,r as Ae,w as U,t as X,aJ as fe,j as $e,p as gt,n as wt,aK as yt,B as Se,l as co,h as be,A as Ze,aL as uo,aM as fo}from"./index-B6UOFOIN.js";import{g as po,p as Ue,P as qe,V as ho,a as mo,B as vo,h as Je,r as bo,c as go,E as wo}from"./create-C20cwWI8.js";import{I as yo}from"./Input-URp_2KYm.js";import{N as re,f as Qe,_ as kt}from"./_plugin-vue_export-helper-DMKD2fLS.js";import{c as ko,n as xo,g as So,S as _o,G as Co}from"./statusGroups-mhM7XihY.js";import{u as De}from"./use-merged-state-aWuSxL1e.js";import{u as $o}from"./composables-DUWzjM8C.js";import{u as zo,n as _e,r as et,f as Ro}from"./format-w1AFFklI.js";import{S as No}from"./Spin-WHRpiRFi.js";import{S as Po}from"./Switch-JviXEaeO.js";import{B as Oo}from"./BugOutline-Cmy9KO4g.js";import{T as Bo}from"./TimeOutline-CRAIGPfX.js";import{S as Mo}from"./SparklesOutline-fZPSC4d4.js";import{S as To}from"./ServerOutline-ZN547MKX.js";import{H as Eo}from"./HardwareChipOutline-BADyhW3e.js";import{S as Io}from"./SettingsOutline-CYXrxVEH.js";import{N as xt,C as Ao}from"./NotificationsOutline-PNL_jFBA.js";import{S as Do}from"./SearchOutline-SWXF3SVy.js";import{C as Fo}from"./ChevronDownOutline-Bm1HaKlR.js";function Ho(e={},t){const o=Nt({ctrl:!1,command:!1,win:!1,shift:!1,tab:!1}),{keydown:n,keyup:i}=e,r=u=>{switch(u.key){case"Control":o.ctrl=!0;break;case"Meta":o.command=!0,o.win=!0;break;case"Shift":o.shift=!0;break;case"Tab":o.tab=!0;break}n!==void 0&&Object.keys(n).forEach(_=>{if(_!==u.key)return;const m=n[_];if(typeof m=="function")m(u);else{const{stop:x=!1,prevent:y=!1}=m;x&&u.stopPropagation(),y&&u.preventDefault(),m.handler(u)}})},f=u=>{switch(u.key){case"Control":o.ctrl=!1;break;case"Meta":o.command=!1,o.win=!1;break;case"Shift":o.shift=!1;break;case"Tab":o.tab=!1;break}i!==void 0&&Object.keys(i).forEach(_=>{if(_!==u.key)return;const m=i[_];if(typeof m=="function")m(u);else{const{stop:x=!1,prevent:y=!1}=m;x&&u.stopPropagation(),y&&u.preventDefault(),m.handler(u)}})},g=()=>{(t===void 0||t.value)&&(ke("keydown",document,r),ke("keyup",document,f)),t!==void 0&&pe(t,u=>{u?(ke("keydown",document,r),ke("keyup",document,f)):(xe("keydown",document,r),xe("keyup",document,f))})};return Pt()?(Ot(g),lt(()=>{(t===void 0||t.value)&&(xe("keydown",document,r),xe("keyup",document,f))})):g(),Rt(o)}var tt=D({name:"SlotMachineNumber",props:{clsPrefix:{type:String,required:!0},value:{type:[Number,String],required:!0},oldOriginalNumber:{type:Number,default:void 0},newOriginalNumber:{type:Number,default:void 0}},setup(e){const t=I(null),o=I(e.value),n=I(e.value),i=I("up"),r=I(!1),f=k(()=>r.value?`${e.clsPrefix}-base-slot-machine-current-number--${i.value}-scroll`:null),g=k(()=>r.value?`${e.clsPrefix}-base-slot-machine-old-number--${i.value}-scroll`:null);pe(Q(e,"value"),(m,x)=>{o.value=x,n.value=m,Ve(u)});function u(){const m=e.newOriginalNumber,x=e.oldOriginalNumber;x===void 0||m===void 0||(m>x?_("up"):x>m&&_("down"))}function _(m){i.value=m,r.value=!1,Ve(()=>{t.value?.offsetWidth,r.value=!0})}return()=>{const{clsPrefix:m}=e;return a(),h("span",{ref:t,class:N(`${m}-base-slot-machine-number`)},[o.value!==null?(a(),h("span",{key:0,class:N([`${m}-base-slot-machine-old-number ${m}-base-slot-machine-old-number--top`,g.value])},[C(()=>o.value)],2)):C(()=>null),s("span",{class:N([`${m}-base-slot-machine-current-number`,f.value])},[s("span",{ref:"numberWrapper",class:N([`${m}-base-slot-machine-current-number__inner`,typeof e.value!="number"&&`${m}-base-slot-machine-current-number__inner--not-number`])},[C(()=>n.value)],2)],2),o.value!==null?(a(),h("span",{key:2,class:N([`${m}-base-slot-machine-old-number ${m}-base-slot-machine-old-number--bottom`,g.value])},[C(()=>o.value)],2)):C(()=>null)],2)}}});const{cubicBezierEaseOut:he}=ge;function Ko({duration:e=".2s"}={}){return[v("&.fade-up-width-expand-transition-leave-active",{transition:`
 opacity ${e} ${he},
 max-width ${e} ${he},
 transform ${e} ${he}
 `}),v("&.fade-up-width-expand-transition-enter-active",{transition:`
 opacity ${e} ${he},
 max-width ${e} ${he},
 transform ${e} ${he}
 `}),v("&.fade-up-width-expand-transition-enter-to",{opacity:1,transform:"translateX(0) translateY(0)"}),v("&.fade-up-width-expand-transition-enter-from",{maxWidth:"0 !important",opacity:0,transform:"translateY(60%)"}),v("&.fade-up-width-expand-transition-leave-from",{opacity:1,transform:"translateY(0)"}),v("&.fade-up-width-expand-transition-leave-to",{maxWidth:"0 !important",opacity:0,transform:"translateY(60%)"})]}var Lo=v([v("@keyframes n-base-slot-machine-fade-up-in",`
 from {
 transform: translateY(60%);
 opacity: 0;
 }
 to {
 transform: translateY(0);
 opacity: 1;
 }
 `),v("@keyframes n-base-slot-machine-fade-down-in",`
 from {
 transform: translateY(-60%);
 opacity: 0;
 }
 to {
 transform: translateY(0);
 opacity: 1;
 }
 `),v("@keyframes n-base-slot-machine-fade-up-out",`
 from {
 transform: translateY(0%);
 opacity: 1;
 }
 to {
 transform: translateY(-60%);
 opacity: 0;
 }
 `),v("@keyframes n-base-slot-machine-fade-down-out",`
 from {
 transform: translateY(0%);
 opacity: 1;
 }
 to {
 transform: translateY(60%);
 opacity: 0;
 }
 `),R("base-slot-machine",`
 overflow: hidden;
 white-space: nowrap;
 display: inline-block;
 height: 18px;
 line-height: 18px;
 `,[R("base-slot-machine-number",`
 display: inline-block;
 position: relative;
 height: 18px;
 width: .6em;
 max-width: .6em;
 `,[Ko({duration:".2s"}),Bt({duration:".2s",delay:"0s"}),R("base-slot-machine-old-number",`
 display: inline-block;
 opacity: 0;
 position: absolute;
 left: 0;
 right: 0;
 `,[E("top",{transform:"translateY(-100%)"}),E("bottom",{transform:"translateY(100%)"}),E("down-scroll",{animation:"n-base-slot-machine-fade-down-out .2s cubic-bezier(0, 0, .2, 1)",animationIterationCount:1}),E("up-scroll",{animation:"n-base-slot-machine-fade-up-out .2s cubic-bezier(0, 0, .2, 1)",animationIterationCount:1})]),R("base-slot-machine-current-number",`
 display: inline-block;
 position: absolute;
 left: 0;
 top: 0;
 bottom: 0;
 right: 0;
 opacity: 1;
 transform: translateY(0);
 width: .6em;
 `,[E("down-scroll",{animation:"n-base-slot-machine-fade-down-in .2s cubic-bezier(0, 0, .2, 1)",animationIterationCount:1}),E("up-scroll",{animation:"n-base-slot-machine-fade-up-in .2s cubic-bezier(0, 0, .2, 1)",animationIterationCount:1}),G("inner",`
 display: inline-block;
 position: absolute;
 right: 0;
 top: 0;
 width: .6em;
 `,[E("not-number",`
 right: unset;
 left: 0;
 `)])])])])]),jo=D({name:"BaseSlotMachine",props:{clsPrefix:{type:String,required:!0},value:{type:[Number,String],default:0},max:{type:Number,default:void 0},appeared:{type:Boolean,required:!0}},setup(e){Mt("-base-slot-machine",Lo,Q(e,"clsPrefix"));const t=I(),o=I(),n=k(()=>{if(typeof e.value=="string")return[];if(e.value<1)return[0];const i=[];let r=e.value;for(e.max!==void 0&&(r=Math.min(e.max,r));r>=1;)i.push(r%10),r/=10,r=Math.floor(r);return i.reverse(),i});return pe(Q(e,"value"),(i,r)=>{typeof i=="string"?(o.value=void 0,t.value=void 0):typeof r=="string"?(o.value=i,t.value=void 0):(o.value=i,t.value=r)}),()=>{const{value:i,clsPrefix:r}=e;return typeof i=="number"?(a(),h("span",{key:1,class:N(`${r}-base-slot-machine`)},[B(Tt,{name:"fade-up-width-expand-transition",tag:"span"},{default:()=>n.value.map((f,g)=>(a(),M(tt,{clsPrefix:r,key:n.value.length-g-1,oldOriginalNumber:t.value,newOriginalNumber:o.value,value:f},null,8,["clsPrefix","oldOriginalNumber","newOriginalNumber","value"])))},1024),B(Et,{key:"+",width:!0},{default:()=>e.max!==void 0&&e.max<i?(a(),M(tt,{key:2,clsPrefix:r,value:"+"},null,8,["clsPrefix"])):null},1024)],2)):(a(),h("span",{key:3,class:N(`${r}-base-slot-machine`)},[C(()=>i)],2))}}});function Wo(e){const{errorColor:t,infoColor:o,successColor:n,warningColor:i,fontFamily:r}=e;return{color:t,colorInfo:o,colorSuccess:n,colorError:t,colorWarning:i,fontSize:"12px",fontFamily:r}}const Uo={common:dt,self:Wo};var qo=v([v("@keyframes badge-wave-spread",{from:{boxShadow:"0 0 0.5px 0px var(--n-ripple-color)",opacity:.6},to:{boxShadow:"0 0 0.5px 4.5px var(--n-ripple-color)",opacity:0}}),R("badge",`
 display: inline-flex;
 position: relative;
 vertical-align: middle;
 font-family: var(--n-font-family);
 `,[E("as-is",[R("badge-sup",{position:"static",transform:"translateX(0)"},[Ee({transformOrigin:"left bottom",originalTransform:"translateX(0)"})])]),E("dot",[R("badge-sup",`
 height: 8px;
 width: 8px;
 padding: 0;
 min-width: 8px;
 left: 100%;
 bottom: calc(100% - 4px);
 `,[v("::before","border-radius: 4px;")])]),R("badge-sup",`
 background: var(--n-color);
 transition:
 background-color .3s var(--n-bezier),
 color .3s var(--n-bezier);
 color: #FFF;
 position: absolute;
 height: 18px;
 line-height: 18px;
 border-radius: 9px;
 padding: 0 6px;
 text-align: center;
 font-size: var(--n-font-size);
 transform: translateX(-50%);
 left: 100%;
 bottom: calc(100% - 9px);
 font-variant-numeric: tabular-nums;
 z-index: 2;
 display: flex;
 align-items: center;
 `,[Ee({transformOrigin:"left bottom",originalTransform:"translateX(-50%)"}),R("base-wave",{zIndex:1,animationDuration:"2s",animationIterationCount:"infinite",animationDelay:"1s",animationTimingFunction:"var(--n-ripple-bezier)",animationName:"badge-wave-spread"}),v("&::before",`
 opacity: 0;
 transform: scale(1);
 border-radius: 9px;
 content: "";
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 `)])])]);const Yo=["title"],Vo={...ue.props,value:[String,Number],max:Number,dot:Boolean,type:{type:String,default:"default"},show:{type:Boolean,default:!0},showZero:Boolean,processing:Boolean,color:String,offset:Array};var Xo=D({name:"Badge",props:Vo,setup(e,{slots:t}){const{mergedClsPrefixRef:o,inlineThemeDisabled:n,mergedRtlRef:i}=ye(e),r=ue("Badge","-badge",qo,Uo,e,o),f=I(!1),g=()=>{f.value=!0},u=()=>{f.value=!1},_=k(()=>e.show&&(e.dot||e.value!==void 0&&!(!e.showZero&&Number(e.value)<=0)||!Dt(t.value)));ct(()=>{_.value&&(f.value=!0)});const m=ut("Badge",i,o),x=k(()=>{const{type:b,color:T}=e,{common:{cubicBezierEaseInOut:K,cubicBezierEaseOut:V},self:{[ce("color",b)]:Y,fontFamily:Z,fontSize:J}}=r.value;return{"--n-font-size":J,"--n-font-family":Z,"--n-color":T||Y,"--n-ripple-color":T||Y,"--n-bezier":K,"--n-ripple-bezier":V}}),y=n?He("badge",k(()=>{let b="";const{type:T,color:K}=e;return T&&(b+=T[0]),K&&(b+=Ft(K)),b}),x,e):void 0,j=k(()=>{const{offset:b}=e;if(!b)return;const[T,K]=b,V=typeof T=="number"?`${T}px`:T,Y=typeof K=="number"?`${K}px`:K;return{transform:`translate(calc(${m?.value?"50%":"-50%"} + ${V}), ${Y})`}});return{rtlEnabled:m,mergedClsPrefix:o,appeared:f,showBadge:_,handleAfterEnter:g,handleAfterLeave:u,cssVars:n?void 0:x,themeClass:y?.themeClass,onRender:y?.onRender,offsetStyle:j}},render(){const{mergedClsPrefix:e,onRender:t,themeClass:o,$slots:n}=this;t?.();const i=n.default?.();return a(),h("div",{class:N([`${e}-badge`,this.rtlEnabled&&`${e}-badge--rtl`,o,{[`${e}-badge--dot`]:this.dot,[`${e}-badge--as-is`]:!i}]),style:ee(this.cssVars)},[C(()=>i),(a(),M(we,{name:"fade-in-scale-up-transition",onAfterEnter:this.handleAfterEnter,onAfterLeave:this.handleAfterLeave},{default:()=>this.showBadge?(a(),h("sup",{key:1,class:N(`${e}-badge-sup`),title:po(this.value),style:ee(this.offsetStyle)},[C(()=>It(n.value,()=>[this.dot?null:(a(),M(jo,{key:2,clsPrefix:e,appeared:this.appeared,max:this.max,value:this.value},null,8,["clsPrefix","appeared","max","value"]))])),this.processing?(a(),M(At,{key:0,clsPrefix:e},null,8,["clsPrefix"])):C(()=>null)],14,Yo)):null},1032,["onAfterEnter","onAfterLeave"]))],6)}}),Go=D({name:"ChevronRight",render(){return(()=>{const e=Ht("6ab04425f4fcb756");return e[0]||(e[0]=s("svg",{viewBox:"0 0 16 16",fill:"none",xmlns:"http://www.w3.org/2000/svg"},[s("path",{d:"M5.64645 3.14645C5.45118 3.34171 5.45118 3.65829 5.64645 3.85355L9.79289 8L5.64645 12.1464C5.45118 12.3417 5.45118 12.6583 5.64645 12.8536C5.84171 13.0488 6.15829 13.0488 6.35355 12.8536L10.8536 8.35355C11.0488 8.15829 11.0488 7.84171 10.8536 7.64645L6.35355 3.14645C6.15829 2.95118 5.84171 2.95118 5.64645 3.14645Z",fill:"currentColor"})],-1))})()}});function Zo(e){const{borderRadius:t,boxShadow2:o,baseColor:n}=e;return{...jt,borderRadius:t,boxShadow:o,color:Wt(n,"rgba(0, 0, 0, .85)"),textColor:n}}const Jo=Kt({name:"Tooltip",common:dt,peers:{Popover:Lt},self:Zo}),Qo={...Ue,...ue.props};var en=D({name:"Tooltip",props:Qo,slots:Object,__popover__:!0,setup(e){const{mergedClsPrefixRef:t}=ye(e),o=ue("Tooltip","-tooltip",void 0,Jo,e,t),n=I(null);return{syncPosition(){n.value.syncPosition()},setShow(i){n.value.setShow(i)},popoverRef:n,mergedTheme:o,popoverThemeOverrides:k(()=>o.value.self)}},render(){const{mergedTheme:e,internalExtraClass:t}=this;return me(qe,{...this.$props,theme:e.peers.Popover,themeOverrides:e.peerOverrides.Popover,builtinThemeOverrides:this.popoverThemeOverrides,internalExtraClass:t.concat("tooltip"),ref:"popoverRef"},this.$slots)}});const Ye=Ke("n-dropdown-menu"),Re=Ke("n-dropdown"),ot=Ke("n-dropdown-option");var St=D({name:"DropdownDivider",props:{clsPrefix:{type:String,required:!0}},render(){return a(),h("div",{class:N(`${this.clsPrefix}-dropdown-divider`)},null,2)}});function Fe(e,t){return e.type==="submenu"||e.type===void 0&&e[t]!==void 0}function tn(e){return e.type==="group"}function _t(e){return e.type==="divider"}function on(e){return e.type==="render"}function nn(e,t,o){const n=I(e.value);let i=null;return pe(e,r=>{i!==null&&window.clearTimeout(i),r===!0?o&&!o.value?n.value=!0:i=window.setTimeout(()=>{n.value=!0},t):n.value=!1}),n}var Ct=D({name:"DropdownOption",props:{clsPrefix:{type:String,required:!0},tmNode:{type:Object,required:!0},parentKey:{type:[String,Number],default:null},placement:{type:String,default:"right-start"},props:Object,scrollable:Boolean},setup(e){const t=le(Re),{hoverKeyRef:o,keyboardKeyRef:n,lastToggledSubmenuKeyRef:i,pendingKeyPathRef:r,activeKeyPathRef:f,animatedRef:g,mergedShowRef:u,renderLabelRef:_,renderIconRef:m,labelFieldRef:x,childrenFieldRef:y,renderOptionRef:j,nodePropsRef:b,menuPropsRef:T}=t,K=le(ot,null),V=le(Ye),Y=le(Le),Z=k(()=>e.tmNode.rawNode),J=k(()=>{const{value:p}=y;return Fe(e.tmNode.rawNode,p)}),oe=k(()=>{const{disabled:p}=e.tmNode;return p}),S=k(()=>{if(!J.value)return!1;const{key:p,disabled:z}=e.tmNode;if(z)return!1;const{value:q}=o,{value:ae}=n,{value:ve}=i,{value:se}=r;return q!==null?se.includes(p):ae!==null?se.includes(p)&&se[se.length-1]!==p:ve!==null?se.includes(p):!1}),L=k(()=>n.value===null&&!g.value),W=nn(S,300,L),P=k(()=>!!K?.enteringSubmenuRef.value),$=I(!1);ie(ot,{enteringSubmenuRef:$});function A(){$.value=!0}function c(){$.value=!1}function l(){const{parentKey:p,tmNode:z}=e;z.disabled||u.value&&(i.value=p,n.value=null,o.value=z.key)}function O(){const{tmNode:p}=e;p.disabled||u.value&&o.value!==p.key&&l()}function w(p){if(e.tmNode.disabled||!u.value)return;const{relatedTarget:z}=p;z&&!Je({target:z},"dropdownOption")&&!Je({target:z},"scrollbarRail")&&(o.value=null)}function F(){const{value:p}=J,{tmNode:z}=e;u.value&&!p&&!z.disabled&&(t.doSelect(z.key,z.rawNode),t.doUpdateShow(!1))}return{labelField:x,renderLabel:_,renderIcon:m,siblingHasIcon:V.showIconRef,siblingHasSubmenu:V.hasSubmenuRef,menuProps:T,popoverBody:Y,animated:g,mergedShowSubmenu:k(()=>W.value&&!P.value),rawNode:Z,hasSubmenu:J,pending:Ce(()=>{const{value:p}=r,{key:z}=e.tmNode;return p.includes(z)}),childActive:Ce(()=>{const{value:p}=f,{key:z}=e.tmNode,q=p.findIndex(ae=>z===ae);return q===-1?!1:q<p.length-1}),active:Ce(()=>{const{value:p}=f,{key:z}=e.tmNode,q=p.findIndex(ae=>z===ae);return q===-1?!1:q===p.length-1}),mergedDisabled:oe,renderOption:j,nodeProps:b,handleClick:F,handleMouseMove:O,handleMouseEnter:l,handleMouseLeave:w,handleSubmenuBeforeEnter:A,handleSubmenuAfterEnter:c}},render(){const{animated:e,rawNode:t,mergedShowSubmenu:o,clsPrefix:n,siblingHasIcon:i,siblingHasSubmenu:r,renderLabel:f,renderIcon:g,renderOption:u,nodeProps:_,props:m,scrollable:x}=this;let y=null;if(o){const K=this.menuProps?.(t,t.children);y=(V=>(a(),M($t,de({key:1},K,{clsPrefix:n,scrollable:this.scrollable,tmNodes:this.tmNode.children,parentKey:this.tmNode.key}),null,16,["clsPrefix","scrollable","tmNodes","parentKey"])))()}const j={class:[`${n}-dropdown-option-body`,this.pending&&`${n}-dropdown-option-body--pending`,this.active&&`${n}-dropdown-option-body--active`,this.childActive&&`${n}-dropdown-option-body--child-active`,this.mergedDisabled&&`${n}-dropdown-option-body--disabled`],onMousemove:this.handleMouseMove,onMouseenter:this.handleMouseEnter,onMouseleave:this.handleMouseLeave,onClick:this.handleClick},b=_?.(t),T=(a(),h("div",de({class:[`${n}-dropdown-option`,b?.class],"data-dropdown-option":!0},b),[C(()=>me("div",de(j,m),[(a(),h("div",{class:N([`${n}-dropdown-option-body__prefix`,i&&`${n}-dropdown-option-body__prefix--show-icon`])},[C(()=>[g?g(t):ze(t.icon)])],2)),(a(),h("div",{"data-dropdown-option":!0,class:N(`${n}-dropdown-option-body__label`)},[f?(a(),h(te,{key:0},[C(()=>f(t))],64)):(a(),h(te,{key:1},[C(()=>ze(t[this.labelField]??t.title))],64))],2)),(a(),h("div",{"data-dropdown-option":!0,class:N([`${n}-dropdown-option-body__suffix`,r&&`${n}-dropdown-option-body__suffix--has-submenu`])},[this.hasSubmenu?(a(),M(re,{key:0},{_:1,default:ft(()=>(a(),M(Go)))})):C(()=>null)],2))])),this.hasSubmenu?(a(),M(vo,{key:0},{default:()=>[(a(),M(ho,null,{default:()=>(a(),h("div",{class:N(`${n}-dropdown-offset-container`)},[(a(),M(mo,{show:this.mergedShowSubmenu,placement:this.placement,to:x&&this.popoverBody||void 0,teleportDisabled:!x},{default:()=>(a(),h("div",{class:N(`${n}-dropdown-menu-wrapper`)},[e?(a(),M(we,{key:0,onBeforeEnter:this.handleSubmenuBeforeEnter,onAfterEnter:this.handleSubmenuAfterEnter,name:"fade-in-scale-up-transition",appear:!0},{default:()=>y},1032,["onBeforeEnter","onAfterEnter"])):(a(),h(te,{key:1},[C(()=>y)],64))],2))},1032,["show","placement","to","teleportDisabled"]))],2))},1024))]},1024)):C(()=>null)],16));return u?u({node:T,option:t}):T}}),rn=D({name:"DropdownGroupHeader",props:{clsPrefix:{type:String,required:!0},tmNode:{type:Object,required:!0}},setup(){const{showIconRef:e,hasSubmenuRef:t}=le(Ye),{renderLabelRef:o,labelFieldRef:n,nodePropsRef:i,renderOptionRef:r}=le(Re);return{labelField:n,showIcon:e,hasSubmenu:t,renderLabel:o,nodeProps:i,renderOption:r}},render(){const{clsPrefix:e,hasSubmenu:t,showIcon:o,nodeProps:n,renderLabel:i,renderOption:r}=this,{rawNode:f}=this.tmNode,g=(a(),h("div",de({class:`${e}-dropdown-option`},n?.(f)),[s("div",{class:N(`${e}-dropdown-option-body ${e}-dropdown-option-body--group`)},[s("div",{"data-dropdown-option":!0,class:N([`${e}-dropdown-option-body__prefix`,o&&`${e}-dropdown-option-body__prefix--show-icon`])},[C(()=>ze(f.icon))],2),s("div",{class:N(`${e}-dropdown-option-body__label`),"data-dropdown-option":!0},[i?(a(),h(te,{key:0},[C(()=>i(f))],64)):(a(),h(te,{key:1},[C(()=>ze(f.title??f[this.labelField]))],64))],2),s("div",{class:N([`${e}-dropdown-option-body__suffix`,t&&`${e}-dropdown-option-body__suffix--has-submenu`]),"data-dropdown-option":!0},null,2)],2)],16));return r?r({node:g,option:f}):g}}),an=D({name:"NDropdownGroup",props:{clsPrefix:{type:String,required:!0},tmNode:{type:Object,required:!0},parentKey:{type:[String,Number],default:null}},render(){const{tmNode:e,parentKey:t,clsPrefix:o}=this,{children:n}=e;return a(),h(te,null,[(a(),M(rn,{clsPrefix:o,tmNode:e,key:e.key},null,8,["clsPrefix","tmNode"])),C(()=>n?.map(i=>{const{rawNode:r}=i;return r.show===!1?null:_t(r)?me(St,{clsPrefix:o,key:i.key}):i.isGroup?(Ut("dropdown","`group` node is not allowed to be put in `group` node."),null):(a(),M(Ct,{clsPrefix:o,tmNode:i,parentKey:t,key:i.key},null,8,["clsPrefix","tmNode","parentKey"]))}))],64)}}),sn=D({name:"DropdownRenderOption",props:{tmNode:{type:Object,required:!0}},render(){const{rawNode:{render:e,props:t}}=this.tmNode;return me("div",t,[e?.()])}}),$t=D({name:"DropdownMenu",props:{scrollable:Boolean,showArrow:Boolean,arrowStyle:[String,Object],clsPrefix:{type:String,required:!0},tmNodes:{type:Array,default:()=>[]},parentKey:{type:[String,Number],default:null}},setup(e){const{renderIconRef:t,childrenFieldRef:o}=le(Re);ie(Ye,{showIconRef:k(()=>{const i=t.value;return e.tmNodes.some(r=>{if(r.isGroup)return r.children?.some(({rawNode:g})=>i?i(g):g.icon);const{rawNode:f}=r;return i?i(f):f.icon})}),hasSubmenuRef:k(()=>{const{value:i}=o;return e.tmNodes.some(r=>{if(r.isGroup)return r.children?.some(({rawNode:g})=>Fe(g,i));const{rawNode:f}=r;return Fe(f,i)})})});const n=I(null);return ie(pt,null),ie(ht,null),ie(Le,n),{bodyRef:n}},render(){const{parentKey:e,clsPrefix:t,scrollable:o}=this,n=this.tmNodes.map(i=>{const{rawNode:r}=i;return r.show===!1?null:on(r)?(a(),M(sn,{tmNode:i,key:i.key},null,8,["tmNode"])):_t(r)?(a(),M(St,{clsPrefix:t,key:i.key},null,8,["clsPrefix"])):tn(r)?(a(),M(an,{clsPrefix:t,tmNode:i,parentKey:e,key:i.key},null,8,["clsPrefix","tmNode","parentKey"])):(a(),M(Ct,{clsPrefix:t,tmNode:i,parentKey:e,key:i.key,props:r.props,scrollable:o},null,8,["clsPrefix","tmNode","parentKey","props","scrollable"]))});return a(),h("div",{class:N([`${t}-dropdown-menu`,o&&`${t}-dropdown-menu--scrollable`]),ref:"bodyRef"},[o?(a(),M(qt,{key:0,contentClass:`${t}-dropdown-menu__content`},{default:()=>n},1032,["contentClass"])):(a(),h(te,{key:1},[C(()=>n)],64)),this.showArrow?(a(),h(te,{key:2},[C(()=>bo({clsPrefix:t,arrowStyle:this.arrowStyle,arrowClass:void 0,arrowWrapperClass:void 0,arrowWrapperStyle:void 0}))],64)):C(()=>null)],2)}}),ln=R("dropdown-menu",`
 transform-origin: var(--v-transform-origin);
 background-color: var(--n-color);
 border-radius: var(--n-border-radius);
 box-shadow: var(--n-box-shadow);
 position: relative;
 transition:
 background-color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier);
`,[Ee(),R("dropdown-option",`
 position: relative;
 `,[v("a",`
 text-decoration: none;
 color: inherit;
 outline: none;
 `,[v("&::before",`
 content: "";
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 `)]),R("dropdown-option-body",`
 display: flex;
 cursor: pointer;
 position: relative;
 height: var(--n-option-height);
 line-height: var(--n-option-height);
 font-size: var(--n-font-size);
 color: var(--n-option-text-color);
 transition: color .3s var(--n-bezier);
 `,[v("&::before",`
 content: "";
 position: absolute;
 top: 0;
 bottom: 0;
 left: 4px;
 right: 4px;
 transition: background-color .3s var(--n-bezier);
 border-radius: var(--n-border-radius);
 `),Xe("disabled",[E("pending",`
 color: var(--n-option-text-color-hover);
 `,[G("prefix, suffix",`
 color: var(--n-option-text-color-hover);
 `),v("&::before","background-color: var(--n-option-color-hover);")]),E("active",`
 color: var(--n-option-text-color-active);
 `,[G("prefix, suffix",`
 color: var(--n-option-text-color-active);
 `),v("&::before","background-color: var(--n-option-color-active);")]),E("child-active",`
 color: var(--n-option-text-color-child-active);
 `,[G("prefix, suffix",`
 color: var(--n-option-text-color-child-active);
 `)])]),E("disabled",`
 cursor: not-allowed;
 opacity: var(--n-option-opacity-disabled);
 `),E("group",`
 font-size: calc(var(--n-font-size) - 1px);
 color: var(--n-group-header-text-color);
 `,[G("prefix",`
 width: calc(var(--n-option-prefix-width) / 2);
 `,[E("show-icon",`
 width: calc(var(--n-option-icon-prefix-width) / 2);
 `)])]),G("prefix",`
 width: var(--n-option-prefix-width);
 display: flex;
 justify-content: center;
 align-items: center;
 color: var(--n-prefix-color);
 transition: color .3s var(--n-bezier);
 z-index: 1;
 `,[E("show-icon",`
 width: var(--n-option-icon-prefix-width);
 `),R("icon",`
 font-size: var(--n-option-icon-size);
 `)]),G("label",`
 white-space: nowrap;
 flex: 1;
 z-index: 1;
 `),G("suffix",`
 box-sizing: border-box;
 flex-grow: 0;
 flex-shrink: 0;
 display: flex;
 justify-content: flex-end;
 align-items: center;
 min-width: var(--n-option-suffix-width);
 padding: 0 8px;
 transition: color .3s var(--n-bezier);
 color: var(--n-suffix-color);
 z-index: 1;
 `,[E("has-submenu",`
 width: var(--n-option-icon-suffix-width);
 `),R("icon",`
 font-size: var(--n-option-icon-size);
 `)]),R("dropdown-menu","pointer-events: all;")]),R("dropdown-offset-container",`
 pointer-events: none;
 position: absolute;
 left: 0;
 right: 0;
 top: -4px;
 bottom: -4px;
 `)]),R("dropdown-divider",`
 transition: background-color .3s var(--n-bezier);
 background-color: var(--n-divider-color);
 height: 1px;
 margin: 4px 0;
 `),R("dropdown-menu-wrapper",`
 transform-origin: var(--v-transform-origin);
 width: fit-content;
 `),v(">",[R("scrollbar",`
 height: inherit;
 max-height: inherit;
 `)]),Xe("scrollable",`
 padding: var(--n-padding);
 `),E("scrollable",[G("content",`
 padding: var(--n-padding);
 `)])]);const dn={animated:{type:Boolean,default:!0},keyboard:{type:Boolean,default:!0},size:String,inverted:Boolean,placement:{type:String,default:"bottom"},onSelect:[Function,Array],options:{type:Array,default:()=>[]},menuProps:Function,showArrow:Boolean,renderLabel:Function,renderIcon:Function,renderOption:Function,nodeProps:Function,labelField:{type:String,default:"label"},keyField:{type:String,default:"key"},childrenField:{type:String,default:"children"},value:[String,Number]},cn=Object.keys(Ue),un={...Ue,...dn,...ue.props};var nt=D({name:"Dropdown",inheritAttrs:!1,props:un,setup(e){const t=I(!1),o=De(Q(e,"show"),t),n=k(()=>{const{keyField:O,childrenField:w}=e;return go(e.options,{getKey(F){return F[O]},getDisabled(F){return F.disabled===!0},getIgnored(F){return F.type==="divider"||F.type==="render"},getChildren(F){return F[w]}})}),i=k(()=>n.value.treeNodes),r=I(null),f=I(null),g=I(null),u=k(()=>r.value??f.value??g.value??null),_=k(()=>n.value.getPath(u.value).keyPath),m=k(()=>n.value.getPath(e.value).keyPath),x=Ce(()=>e.keyboard&&o.value);Ho({keydown:{ArrowUp:{prevent:!0,handler:L},ArrowRight:{prevent:!0,handler:S},ArrowDown:{prevent:!0,handler:W},ArrowLeft:{prevent:!0,handler:oe},Enter:{prevent:!0,handler:P},Escape:J}},x);const{mergedClsPrefixRef:y,inlineThemeDisabled:j,mergedComponentPropsRef:b}=ye(e),T=k(()=>e.size||b?.value?.Dropdown?.size||"medium"),K=ue("Dropdown","-dropdown",ln,Vt,e,y);ie(Re,{labelFieldRef:Q(e,"labelField"),childrenFieldRef:Q(e,"childrenField"),renderLabelRef:Q(e,"renderLabel"),renderIconRef:Q(e,"renderIcon"),hoverKeyRef:r,keyboardKeyRef:f,lastToggledSubmenuKeyRef:g,pendingKeyPathRef:_,activeKeyPathRef:m,animatedRef:Q(e,"animated"),mergedShowRef:o,nodePropsRef:Q(e,"nodeProps"),renderOptionRef:Q(e,"renderOption"),menuPropsRef:Q(e,"menuProps"),doSelect:V,doUpdateShow:Y}),pe(o,O=>{!e.animated&&!O&&Z()});function V(O,w){const{onSelect:F}=e;F&&ne(F,O,w)}function Y(O){const{"onUpdate:show":w,onUpdateShow:F}=e;w&&ne(w,O),F&&ne(F,O),t.value=O}function Z(){r.value=null,f.value=null,g.value=null}function J(){Y(!1)}function oe(){A("left")}function S(){A("right")}function L(){A("up")}function W(){A("down")}function P(){const O=$();O?.isLeaf&&o.value&&(V(O.key,O.rawNode),Y(!1))}function $(){const{value:O}=n,{value:w}=u;return!O||w===null?null:O.getNode(w)??null}function A(O){const{value:w}=u,{value:{getFirstAvailableNode:F}}=n;let p=null;if(w===null){const z=F();z!==null&&(p=z.key)}else{const z=$();if(z){let q;switch(O){case"down":q=z.getNext();break;case"up":q=z.getPrev();break;case"right":q=z.getChild();break;case"left":q=z.getParent()}q&&(p=q.key)}}p!==null&&(r.value=null,f.value=p)}const c=k(()=>{const{inverted:O}=e,w=T.value,{common:{cubicBezierEaseInOut:F},self:p}=K.value,{padding:z,dividerColor:q,borderRadius:ae,optionOpacityDisabled:ve,[ce("optionIconSuffixWidth",w)]:se,[ce("optionSuffixWidth",w)]:Ne,[ce("optionIconPrefixWidth",w)]:Pe,[ce("optionPrefixWidth",w)]:Oe,[ce("fontSize",w)]:Be,[ce("optionHeight",w)]:Me,[ce("optionIconSize",w)]:Te}=p,H={"--n-bezier":F,"--n-font-size":Be,"--n-padding":z,"--n-border-radius":ae,"--n-option-height":Me,"--n-option-prefix-width":Oe,"--n-option-icon-prefix-width":Pe,"--n-option-suffix-width":Ne,"--n-option-icon-suffix-width":se,"--n-option-icon-size":Te,"--n-divider-color":q,"--n-option-opacity-disabled":ve};return O?(H["--n-color"]=p.colorInverted,H["--n-option-color-hover"]=p.optionColorHoverInverted,H["--n-option-color-active"]=p.optionColorActiveInverted,H["--n-option-text-color"]=p.optionTextColorInverted,H["--n-option-text-color-hover"]=p.optionTextColorHoverInverted,H["--n-option-text-color-active"]=p.optionTextColorActiveInverted,H["--n-option-text-color-child-active"]=p.optionTextColorChildActiveInverted,H["--n-prefix-color"]=p.prefixColorInverted,H["--n-suffix-color"]=p.suffixColorInverted,H["--n-group-header-text-color"]=p.groupHeaderTextColorInverted):(H["--n-color"]=p.color,H["--n-option-color-hover"]=p.optionColorHover,H["--n-option-color-active"]=p.optionColorActive,H["--n-option-text-color"]=p.optionTextColor,H["--n-option-text-color-hover"]=p.optionTextColorHover,H["--n-option-text-color-active"]=p.optionTextColorActive,H["--n-option-text-color-child-active"]=p.optionTextColorChildActive,H["--n-prefix-color"]=p.prefixColor,H["--n-suffix-color"]=p.suffixColor,H["--n-group-header-text-color"]=p.groupHeaderTextColor),H}),l=j?He("dropdown",k(()=>`${T.value[0]}${e.inverted?"i":""}`),c,e):void 0;return{mergedClsPrefix:y,mergedTheme:K,mergedSize:T,tmNodes:i,mergedShow:o,handleAfterLeave:()=>{e.animated&&Z()},doUpdateShow:Y,cssVars:j?void 0:c,themeClass:l?.themeClass,onRender:l?.onRender}},render(){const e=(n,i,r,f,g)=>{const{mergedClsPrefix:u,menuProps:_}=this;this.onRender?.();const m=_?.(void 0,this.tmNodes.map(y=>y.rawNode))||{},x={ref:ko(i),class:[n,`${u}-dropdown`,`${u}-dropdown--${this.mergedSize}-size`,this.themeClass],clsPrefix:u,tmNodes:this.tmNodes,style:[...r,this.cssVars],showArrow:this.showArrow,arrowStyle:this.arrowStyle,scrollable:this.scrollable,onMouseenter:f,onMouseleave:g};return me($t,de(this.$attrs,x,m))},{mergedTheme:t}=this,o={show:this.mergedShow,theme:t.peers.Popover,themeOverrides:t.peerOverrides.Popover,internalOnAfterLeave:this.handleAfterLeave,internalRenderBody:e,onUpdateShow:this.doUpdateShow,"onUpdate:show":void 0};return a(),M(qe,Yt(this.$props,cn,o),{_:1,trigger:ft(()=>this.$slots.default?.())},16)}});const fn=["onMouseenter","onMouseleave","onMousedown"],pn={key:1,role:"none"};var hn=D({name:"NDrawerContent",inheritAttrs:!1,props:{blockScroll:Boolean,show:{type:Boolean,default:void 0},displayDirective:{type:String,required:!0},placement:{type:String,required:!0},contentClass:String,contentStyle:[Object,String],nativeScrollbar:{type:Boolean,required:!0},scrollbarProps:Object,trapFocus:{type:Boolean,default:!0},autoFocus:{type:Boolean,default:!0},showMask:{type:[Boolean,String],required:!0},maxWidth:Number,maxHeight:Number,minWidth:Number,minHeight:Number,resizable:Boolean,onClickoutside:Function,onAfterLeave:Function,onAfterEnter:Function,onEsc:Function},setup(e){const t=I(!!e.show),o=I(null),n=le(We);let i=0,r="",f=null;const g=I(!1),u=I(!1),_=k(()=>e.placement==="top"||e.placement==="bottom"),{mergedClsPrefixRef:m,mergedRtlRef:x}=ye(e),y=ut("Drawer",x,m),j=S,b=P=>{u.value=!0,i=_.value?P.clientY:P.clientX,r=document.body.style.cursor,document.body.style.cursor=_.value?"ns-resize":"ew-resize",document.body.addEventListener("mousemove",oe),document.body.addEventListener("mouseleave",j),document.body.addEventListener("mouseup",S)},T=()=>{f!==null&&(window.clearTimeout(f),f=null),u.value?g.value=!0:f=window.setTimeout(()=>{g.value=!0},300)},K=()=>{f!==null&&(window.clearTimeout(f),f=null),g.value=!1},{doUpdateHeight:V,doUpdateWidth:Y}=n,Z=P=>{const{maxWidth:$}=e;if($&&P>$)return $;const{minWidth:A}=e;return A&&P<A?A:P},J=P=>{const{maxHeight:$}=e;if($&&P>$)return $;const{minHeight:A}=e;return A&&P<A?A:P};function oe(P){if(u.value)if(_.value){let $=o.value?.offsetHeight||0;const A=i-P.clientY;$+=e.placement==="bottom"?A:-A,$=J($),V($),i=P.clientY}else{let $=o.value?.offsetWidth||0;const A=i-P.clientX;$+=e.placement==="right"?A:-A,$=Z($),Y($),i=P.clientX}}function S(){u.value&&(i=0,u.value=!1,document.body.style.cursor=r,document.body.removeEventListener("mousemove",oe),document.body.removeEventListener("mouseup",S),document.body.removeEventListener("mouseleave",j))}Gt(()=>{e.show&&(t.value=!0)}),pe(()=>e.show,P=>{P||S()}),lt(()=>{S()});const L=k(()=>{const{show:P}=e,$=[[Ge,P]];return e.showMask||$.push([Jt,e.onClickoutside,void 0,{capture:!0}]),$});function W(){t.value=!1,e.onAfterLeave?.()}return Zt(k(()=>e.blockScroll&&t.value)),ie(ht,o),ie(Le,null),ie(pt,null),{bodyRef:o,rtlEnabled:y,mergedClsPrefix:n.mergedClsPrefixRef,isMounted:n.isMountedRef,mergedTheme:n.mergedThemeRef,displayed:t,transitionName:k(()=>({right:"slide-in-from-right-transition",left:"slide-in-from-left-transition",top:"slide-in-from-top-transition",bottom:"slide-in-from-bottom-transition"})[e.placement]),handleAfterLeave:W,bodyDirectives:L,handleMousedownResizeTrigger:b,handleMouseenterResizeTrigger:T,handleMouseleaveResizeTrigger:K,isDragging:u,isHoverOnResizeTrigger:g}},render(){const{$slots:e,mergedClsPrefix:t}=this;return this.displayDirective==="show"||this.displayed||this.show?Ie((a(),h("div",pn,[(a(),M(Xt,{disabled:!this.showMask||!this.trapFocus,active:this.show,autoFocus:this.autoFocus,onEsc:this.onEsc},{default:()=>(a(),M(we,{name:this.transitionName,appear:this.isMounted,onAfterEnter:this.onAfterEnter,onAfterLeave:this.handleAfterLeave},{default:()=>Ie(me("div",de(this.$attrs,{role:"dialog",ref:"bodyRef","aria-modal":"true",class:[`${t}-drawer`,this.rtlEnabled&&`${t}-drawer--rtl`,`${t}-drawer--${this.placement}-placement`,this.isDragging&&`${t}-drawer--unselectable`,this.nativeScrollbar&&`${t}-drawer--native-scrollbar`]}),[this.resizable?(a(),h("div",{key:2,class:N([`${t}-drawer__resize-trigger`,(this.isDragging||this.isHoverOnResizeTrigger)&&`${t}-drawer__resize-trigger--hover`]),onMouseenter:this.handleMouseenterResizeTrigger,onMouseleave:this.handleMouseleaveResizeTrigger,onMousedown:this.handleMousedownResizeTrigger},null,42,fn)):null,this.nativeScrollbar?(a(),h("div",{key:3,class:N([`${t}-drawer-content-wrapper`,this.contentClass]),style:ee(this.contentStyle),role:"none"},[C(()=>e.default?.())],6)):(a(),M(mt,de({key:4},this.scrollbarProps,{contentStyle:this.contentStyle,contentClass:[`${t}-drawer-content-wrapper`,this.contentClass],theme:this.mergedTheme.peers.Scrollbar,themeOverrides:this.mergedTheme.peerOverrides.Scrollbar}),je(e),1040,["contentStyle","contentClass","theme","themeOverrides"]))]),this.bodyDirectives)},1032,["name","appear","onAfterEnter","onAfterLeave"]))},1032,["disabled","active","autoFocus","onEsc"]))])),[[Ge,this.displayDirective==="if"||this.displayed||this.show]]):null}});const{cubicBezierEaseIn:mn,cubicBezierEaseOut:vn}=ge;function bn({duration:e="0.3s",leaveDuration:t="0.2s",name:o="slide-in-from-bottom"}={}){return[v(`&.${o}-transition-leave-active`,{transition:`transform ${t} ${mn}`}),v(`&.${o}-transition-enter-active`,{transition:`transform ${e} ${vn}`}),v(`&.${o}-transition-enter-to`,{transform:"translateY(0)"}),v(`&.${o}-transition-enter-from`,{transform:"translateY(100%)"}),v(`&.${o}-transition-leave-from`,{transform:"translateY(0)"}),v(`&.${o}-transition-leave-to`,{transform:"translateY(100%)"})]}const{cubicBezierEaseIn:gn,cubicBezierEaseOut:wn}=ge;function yn({duration:e="0.3s",leaveDuration:t="0.2s",name:o="slide-in-from-left"}={}){return[v(`&.${o}-transition-leave-active`,{transition:`transform ${t} ${gn}`}),v(`&.${o}-transition-enter-active`,{transition:`transform ${e} ${wn}`}),v(`&.${o}-transition-enter-to`,{transform:"translateX(0)"}),v(`&.${o}-transition-enter-from`,{transform:"translateX(-100%)"}),v(`&.${o}-transition-leave-from`,{transform:"translateX(0)"}),v(`&.${o}-transition-leave-to`,{transform:"translateX(-100%)"})]}const{cubicBezierEaseIn:kn,cubicBezierEaseOut:xn}=ge;function Sn({duration:e="0.3s",leaveDuration:t="0.2s",name:o="slide-in-from-right"}={}){return[v(`&.${o}-transition-leave-active`,{transition:`transform ${t} ${kn}`}),v(`&.${o}-transition-enter-active`,{transition:`transform ${e} ${xn}`}),v(`&.${o}-transition-enter-to`,{transform:"translateX(0)"}),v(`&.${o}-transition-enter-from`,{transform:"translateX(100%)"}),v(`&.${o}-transition-leave-from`,{transform:"translateX(0)"}),v(`&.${o}-transition-leave-to`,{transform:"translateX(100%)"})]}const{cubicBezierEaseIn:_n,cubicBezierEaseOut:Cn}=ge;function $n({duration:e="0.3s",leaveDuration:t="0.2s",name:o="slide-in-from-top"}={}){return[v(`&.${o}-transition-leave-active`,{transition:`transform ${t} ${_n}`}),v(`&.${o}-transition-enter-active`,{transition:`transform ${e} ${Cn}`}),v(`&.${o}-transition-enter-to`,{transform:"translateY(0)"}),v(`&.${o}-transition-enter-from`,{transform:"translateY(-100%)"}),v(`&.${o}-transition-leave-from`,{transform:"translateY(0)"}),v(`&.${o}-transition-leave-to`,{transform:"translateY(-100%)"})]}var zn=v([R("drawer",`
 word-break: break-word;
 line-height: var(--n-line-height);
 position: absolute;
 pointer-events: all;
 box-shadow: var(--n-box-shadow);
 transition:
 background-color .3s var(--n-bezier),
 color .3s var(--n-bezier);
 background-color: var(--n-color);
 color: var(--n-text-color);
 box-sizing: border-box;
 `,[Sn(),yn(),$n(),bn(),E("unselectable",`
 user-select: none; 
 -webkit-user-select: none;
 `),E("native-scrollbar",[R("drawer-content-wrapper",`
 overflow: auto;
 height: 100%;
 `)]),G("resize-trigger",`
 position: absolute;
 background-color: #0000;
 transition: background-color .3s var(--n-bezier);
 `,[E("hover",`
 background-color: var(--n-resize-trigger-color-hover);
 `)]),R("drawer-content-wrapper",`
 box-sizing: border-box;
 `),R("drawer-content",`
 height: 100%;
 display: flex;
 flex-direction: column;
 `,[E("native-scrollbar",[R("drawer-body-content-wrapper",`
 height: 100%;
 overflow: auto;
 `)]),R("drawer-body",`
 flex: 1 0 0;
 overflow: hidden;
 `),R("drawer-body-content-wrapper",`
 box-sizing: border-box;
 padding: var(--n-body-padding);
 `),R("drawer-header",`
 font-weight: var(--n-title-font-weight);
 line-height: 1;
 font-size: var(--n-title-font-size);
 color: var(--n-title-text-color);
 padding: var(--n-header-padding);
 transition: border .3s var(--n-bezier);
 border-bottom: 1px solid var(--n-divider-color);
 border-bottom: var(--n-header-border-bottom);
 display: flex;
 justify-content: space-between;
 align-items: center;
 `,[G("main",`
 flex: 1;
 `),G("close",`
 margin-left: 6px;
 transition:
 background-color .3s var(--n-bezier),
 color .3s var(--n-bezier);
 `)]),R("drawer-footer",`
 display: flex;
 justify-content: flex-end;
 border-top: var(--n-footer-border-top);
 transition: border .3s var(--n-bezier);
 padding: var(--n-footer-padding);
 `)]),E("right-placement",`
 top: 0;
 bottom: 0;
 right: 0;
 border-top-left-radius: var(--n-border-radius);
 border-bottom-left-radius: var(--n-border-radius);
 `,[G("resize-trigger",`
 width: 3px;
 height: 100%;
 top: 0;
 left: 0;
 transform: translateX(-1.5px);
 cursor: ew-resize;
 `)]),E("left-placement",`
 top: 0;
 bottom: 0;
 left: 0;
 border-top-right-radius: var(--n-border-radius);
 border-bottom-right-radius: var(--n-border-radius);
 `,[G("resize-trigger",`
 width: 3px;
 height: 100%;
 top: 0;
 right: 0;
 transform: translateX(1.5px);
 cursor: ew-resize;
 `)]),E("top-placement",`
 top: 0;
 left: 0;
 right: 0;
 border-bottom-left-radius: var(--n-border-radius);
 border-bottom-right-radius: var(--n-border-radius);
 `,[G("resize-trigger",`
 width: 100%;
 height: 3px;
 bottom: 0;
 left: 0;
 transform: translateY(1.5px);
 cursor: ns-resize;
 `)]),E("bottom-placement",`
 left: 0;
 bottom: 0;
 right: 0;
 border-top-left-radius: var(--n-border-radius);
 border-top-right-radius: var(--n-border-radius);
 `,[G("resize-trigger",`
 width: 100%;
 height: 3px;
 top: 0;
 left: 0;
 transform: translateY(-1.5px);
 cursor: ns-resize;
 `)])]),v("body",[v(">",[R("drawer-container",`
 position: fixed;
 `)])]),R("drawer-container",`
 position: relative;
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 pointer-events: none;
 `,[v("> *",`
 pointer-events: all;
 `)]),R("drawer-mask",`
 background-color: rgba(0, 0, 0, .3);
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 `,[E("invisible",`
 background-color: rgba(0, 0, 0, 0)
 `),Qt({enterDuration:"0.2s",leaveDuration:"0.2s",enterCubicBezier:"var(--n-bezier-in)",leaveCubicBezier:"var(--n-bezier-out)"})])]);const Rn=["onClick"],Nn={...ue.props,show:Boolean,width:[Number,String],height:[Number,String],placement:{type:String,default:"right"},maskClosable:{type:Boolean,default:!0},showMask:{type:[Boolean,String],default:!0},to:[String,Object],displayDirective:{type:String,default:"if"},nativeScrollbar:{type:Boolean,default:!0},zIndex:Number,onMaskClick:Function,scrollbarProps:Object,contentClass:String,contentStyle:[Object,String],trapFocus:{type:Boolean,default:!0},onEsc:Function,autoFocus:{type:Boolean,default:!0},closeOnEsc:{type:Boolean,default:!0},blockScroll:{type:Boolean,default:!0},maxWidth:Number,maxHeight:Number,minWidth:Number,minHeight:Number,resizable:Boolean,defaultWidth:{type:[Number,String],default:251},defaultHeight:{type:[Number,String],default:251},onUpdateWidth:[Function,Array],onUpdateHeight:[Function,Array],"onUpdate:width":[Function,Array],"onUpdate:height":[Function,Array],"onUpdate:show":[Function,Array],onUpdateShow:[Function,Array],onAfterEnter:Function,onAfterLeave:Function,drawerStyle:[String,Object],drawerClass:String,target:null,onShow:Function,onHide:Function};var Pn=D({name:"Drawer",inheritAttrs:!1,props:Nn,setup(e){const{mergedClsPrefixRef:t,namespaceRef:o,inlineThemeDisabled:n}=ye(e),i=to(),r=ue("Drawer","-drawer",zn,io,e,t),f=I(e.defaultWidth),g=I(e.defaultHeight),u=De(Q(e,"width"),f),_=De(Q(e,"height"),g),m=k(()=>{const{placement:S}=e;return S==="top"||S==="bottom"?"":Qe(u.value)}),x=k(()=>{const{placement:S}=e;return S==="left"||S==="right"?"":Qe(_.value)}),y=S=>{const{onUpdateWidth:L,"onUpdate:width":W}=e;L&&ne(L,S),W&&ne(W,S),f.value=S},j=S=>{const{onUpdateHeight:L,"onUpdate:width":W}=e;L&&ne(L,S),W&&ne(W,S),g.value=S},b=k(()=>[{width:m.value,height:x.value},e.drawerStyle||""]);function T(S){const{onMaskClick:L,maskClosable:W}=e;W&&Z(!1),L&&L(S)}function K(S){T(S)}const V=oo();function Y(S){e.onEsc?.(),e.show&&e.closeOnEsc&&no(S)&&(V.value||Z(!1))}function Z(S){const{onHide:L,onUpdateShow:W,"onUpdate:show":P}=e;W&&ne(W,S),P&&ne(P,S),L&&!S&&ne(L,S)}ie(We,{isMountedRef:i,mergedThemeRef:r,mergedClsPrefixRef:t,doUpdateShow:Z,doUpdateHeight:j,doUpdateWidth:y});const J=k(()=>{const{common:{cubicBezierEaseInOut:S,cubicBezierEaseIn:L,cubicBezierEaseOut:W},self:{color:P,textColor:$,boxShadow:A,lineHeight:c,headerPadding:l,footerPadding:O,borderRadius:w,bodyPadding:F,titleFontSize:p,titleTextColor:z,titleFontWeight:q,headerBorderBottom:ae,footerBorderTop:ve,closeIconColor:se,closeIconColorHover:Ne,closeIconColorPressed:Pe,closeColorHover:Oe,closeColorPressed:Be,closeIconSize:Me,closeSize:Te,closeBorderRadius:H,resizableTriggerColorHover:zt}}=r.value;return{"--n-line-height":c,"--n-color":P,"--n-border-radius":w,"--n-text-color":$,"--n-box-shadow":A,"--n-bezier":S,"--n-bezier-out":W,"--n-bezier-in":L,"--n-header-padding":l,"--n-body-padding":F,"--n-footer-padding":O,"--n-title-text-color":z,"--n-title-font-size":p,"--n-title-font-weight":q,"--n-header-border-bottom":ae,"--n-footer-border-top":ve,"--n-close-icon-color":se,"--n-close-icon-color-hover":Ne,"--n-close-icon-color-pressed":Pe,"--n-close-size":Te,"--n-close-color-hover":Oe,"--n-close-color-pressed":Be,"--n-close-icon-size":Me,"--n-close-border-radius":H,"--n-resize-trigger-color-hover":zt}}),oe=n?He("drawer",void 0,J,e):void 0;return{mergedClsPrefix:t,namespace:o,mergedBodyStyle:b,handleOutsideClick:K,handleMaskClick:T,handleEsc:Y,mergedTheme:r,cssVars:n?void 0:J,themeClass:oe?.themeClass,onRender:oe?.onRender,isMounted:i}},render(){const{mergedClsPrefix:e}=this;return a(),M(eo,{to:this.to,show:this.show},{default:()=>(this.onRender?.(),Ie((a(),h("div",{class:N([`${e}-drawer-container`,this.namespace,this.themeClass]),style:ee(this.cssVars),role:"none"},[this.showMask?(a(),M(we,{key:0,name:"fade-in-transition",appear:this.isMounted},{default:()=>this.show?(a(),h("div",{key:1,"aria-hidden":!0,class:N([`${e}-drawer-mask`,this.showMask==="transparent"&&`${e}-drawer-mask--invisible`]),onClick:this.handleMaskClick},null,10,Rn)):null},1032,["appear"])):C(()=>null),(a(),M(hn,de(this.$attrs,{class:[this.drawerClass,this.$attrs.class],style:[this.mergedBodyStyle,this.$attrs.style],blockScroll:this.blockScroll,contentStyle:this.contentStyle,contentClass:this.contentClass,placement:this.placement,scrollbarProps:this.scrollbarProps,show:this.show,displayDirective:this.displayDirective,nativeScrollbar:this.nativeScrollbar,onAfterEnter:this.onAfterEnter,onAfterLeave:this.onAfterLeave,trapFocus:this.trapFocus,autoFocus:this.autoFocus,resizable:this.resizable,maxHeight:this.maxHeight,minHeight:this.minHeight,maxWidth:this.maxWidth,minWidth:this.minWidth,showMask:this.showMask,onEsc:this.handleEsc,onClickoutside:this.handleOutsideClick}),je(this.$slots),1040,["class","style","blockScroll","contentStyle","contentClass","placement","scrollbarProps","show","displayDirective","nativeScrollbar","onAfterEnter","onAfterLeave","trapFocus","autoFocus","resizable","maxHeight","minHeight","maxWidth","minWidth","showMask","onEsc","onClickoutside"]))],6)),[[ro,{zIndex:this.zIndex,enabled:this.show}]]))},1032,["to","show"])}});const On={title:String,headerClass:String,headerStyle:[Object,String],footerClass:String,footerStyle:[Object,String],bodyClass:String,bodyStyle:[Object,String],bodyContentClass:String,bodyContentStyle:[Object,String],nativeScrollbar:{type:Boolean,default:!0},scrollbarProps:Object,closable:Boolean};var Bn=D({name:"DrawerContent",props:On,slots:Object,setup(){const e=le(We,null);e||so("drawer-content","`n-drawer-content` must be placed inside `n-drawer`.");const{doUpdateShow:t}=e;function o(){t(!1)}return{handleCloseClick:o,mergedTheme:e.mergedThemeRef,mergedClsPrefix:e.mergedClsPrefixRef}},render(){const{title:e,mergedClsPrefix:t,nativeScrollbar:o,mergedTheme:n,bodyClass:i,bodyStyle:r,bodyContentClass:f,bodyContentStyle:g,headerClass:u,headerStyle:_,footerClass:m,footerStyle:x,scrollbarProps:y,closable:j,$slots:b}=this;return a(),h("div",{role:"none",class:N([`${t}-drawer-content`,o&&`${t}-drawer-content--native-scrollbar`])},[b.header||e||j?(a(),h("div",{key:0,class:N([`${t}-drawer-header`,u]),style:ee(_),role:"none"},[s("div",{class:N(`${t}-drawer-header__main`),role:"heading","aria-level":"1"},[b.header!==void 0?(a(),h(te,{key:0},[C(()=>b.header())],64)):(a(),h(te,{key:1},[C(()=>e)],64))],2),C(()=>j&&(a(),M(ao,{onClick:this.handleCloseClick,clsPrefix:t,class:N(`${t}-drawer-header__close`),absolute:!0},null,8,["onClick","clsPrefix","class"])))],6)):C(()=>null),o?(a(),h("div",{key:2,class:N([`${t}-drawer-body`,i]),style:ee(r),role:"none"},[s("div",{class:N([`${t}-drawer-body-content-wrapper`,f]),style:ee(g),role:"none"},[C(()=>b.default?.())],6)],6)):(a(),M(mt,de({key:3,themeOverrides:n.peerOverrides.Scrollbar,theme:n.peers.Scrollbar},y,{class:`${t}-drawer-body`,contentClass:[`${t}-drawer-body-content-wrapper`,f],contentStyle:g}),je(b),1040,["themeOverrides","theme","class","contentClass","contentStyle"])),b.footer?(a(),h("div",{key:4,class:N([`${t}-drawer-footer`,m]),style:ee(x),role:"none"},[C(()=>b.footer())],6)):C(()=>null)],2)}});const Mn={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},rt=D({name:"DesktopOutline",render:function(t,o){return a(),h("svg",Mn,o[0]||(o[0]=[s("rect",{x:"32",y:"64",width:"448",height:"320",rx:"32",ry:"32",fill:"none",stroke:"currentColor","stroke-linejoin":"round","stroke-width":"32"},null,-1),s("path",{stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32",d:"M304 448l-8-64h-80l-8 64h96z",fill:"currentColor"},null,-1),s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32",d:"M368 448H144"},null,-1),s("path",{d:"M32 304v48a32.09 32.09 0 0 0 32 32h384a32.09 32.09 0 0 0 32-32v-48zm224 64a16 16 0 1 1 16-16a16 16 0 0 1-16 16z",fill:"currentColor"},null,-1)]))}}),Tn={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},En=D({name:"KeyOutline",render:function(t,o){return a(),h("svg",Tn,o[0]||(o[0]=[s("path",{d:"M218.1 167.17c0 13 0 25.6 4.1 37.4c-43.1 50.6-156.9 184.3-167.5 194.5a20.17 20.17 0 0 0-6.7 15c0 8.5 5.2 16.7 9.6 21.3c6.6 6.9 34.8 33 40 28c15.4-15 18.5-19 24.8-25.2c9.5-9.3-1-28.3 2.3-36s6.8-9.2 12.5-10.4s15.8 2.9 23.7 3c8.3.1 12.8-3.4 19-9.2c5-4.6 8.6-8.9 8.7-15.6c.2-9-12.8-20.9-3.1-30.4s23.7 6.2 34 5s22.8-15.5 24.1-21.6s-11.7-21.8-9.7-30.7c.7-3 6.8-10 11.4-11s25 6.9 29.6 5.9c5.6-1.2 12.1-7.1 17.4-10.4c15.5 6.7 29.6 9.4 47.7 9.4c68.5 0 124-53.4 124-119.2S408.5 48 340 48s-121.9 53.37-121.9 119.17zM400 144a32 32 0 1 1-32-32a32 32 0 0 1 32 32z",fill:"none",stroke:"currentColor","stroke-linejoin":"round","stroke-width":"32"},null,-1)]))}}),In={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},An=D({name:"LogOutOutline",render:function(t,o){return a(),h("svg",In,o[0]||(o[0]=[s("path",{d:"M304 336v40a40 40 0 0 1-40 40H104a40 40 0 0 1-40-40V136a40 40 0 0 1 40-40h152c22.09 0 48 17.91 48 40v40",fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32"},null,-1),s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32",d:"M368 336l80-80l-80-80"},null,-1),s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32",d:"M176 256h256"},null,-1)]))}}),Dn={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},Fn=D({name:"MenuOutline",render:function(t,o){return a(),h("svg",Dn,o[0]||(o[0]=[s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-miterlimit":"10","stroke-width":"32",d:"M80 160h352"},null,-1),s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-miterlimit":"10","stroke-width":"32",d:"M80 256h352"},null,-1),s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-miterlimit":"10","stroke-width":"32",d:"M80 352h352"},null,-1)]))}}),Hn={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},it=D({name:"MoonOutline",render:function(t,o){return a(),h("svg",Hn,o[0]||(o[0]=[s("path",{d:"M160 136c0-30.62 4.51-61.61 16-88C99.57 81.27 48 159.32 48 248c0 119.29 96.71 216 216 216c88.68 0 166.73-51.57 200-128c-26.39 11.49-57.38 16-88 16c-119.29 0-216-96.71-216-216z",fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32"},null,-1)]))}}),Kn={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},at=D({name:"SunnyOutline",render:function(t,o){return a(),h("svg",Kn,o[0]||(o[0]=[lo('<path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M256 48v48"></path><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M256 416v48"></path><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M403.08 108.92l-33.94 33.94"></path><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M142.86 369.14l-33.94 33.94"></path><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M464 256h-48"></path><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M96 256H48"></path><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M403.08 403.08l-33.94-33.94"></path><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32" d="M142.86 142.86l-33.94-33.94"></path><circle cx="256" cy="256" r="80" fill="none" stroke="currentColor" stroke-linecap="round" stroke-miterlimit="10" stroke-width="32"></circle>',9)]))}}),Ln={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},jn=D({name:"SyncOutline",render:function(t,o){return a(),h("svg",Ln,o[0]||(o[0]=[s("path",{d:"M434.67 285.59v-29.8c0-98.73-80.24-178.79-179.2-178.79a179 179 0 0 0-140.14 67.36m-38.53 82v29.8C76.8 355 157 435 256 435a180.45 180.45 0 0 0 140-66.92",fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32"},null,-1),s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32",d:"M32 256l44-44l46 44"},null,-1),s("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32",d:"M480 256l-44 44l-46-44"},null,-1)]))}}),Wn={class:"sidebar-inner"},Un={class:"brand"},qn={class:"brand-logo"},Yn={class:"nav"},Vn={class:"label"},Xn={class:"status-list"},Gn=["onClick"],Zn={class:"label"},Jn={class:"sidebar-footer"},Qn={class:"sync-mini"},er={class:"version-line"},tr=D({__name:"SidebarNav",emits:["navigate"],setup(e,{emit:t}){const o=t,n=vt(),i=bt(),r=gt(),f=wt(),g=k(()=>{const x=n.columnCounts&&Object.keys(n.columnCounts).length?n.columnCounts:So(n.counts||{});return _o.map(y=>({...y,count:x[y.key]||0}))}),u=k(()=>[{to:"/tickets",label:"工单看板",icon:Co,badge:n.totalAll,active:r.path==="/tickets"||r.path.startsWith("/tickets/")},{to:"/history",label:"历史任务",icon:Bo,badge:0,active:r.path==="/history"},{to:"/assistant",label:"AI 助手",icon:Mo,badge:0,active:r.path==="/assistant"},{to:"/resources",label:"资源管理",icon:To,badge:0,active:r.path==="/resources"},{to:"/agents",label:"Agent 管理",icon:Eo,badge:0,active:r.path==="/agents"},{to:"/settings",label:"设置",icon:Io,badge:0,active:r.path==="/settings"},{to:"/notifications",label:"通知中心",icon:xt,badge:n.unread,active:r.path==="/notifications",danger:!0}]);function _(x){f.push({path:"/tickets",query:{status:x}}),o("navigate")}function m(x){const y=typeof r.query.status=="string"?xo(r.query.status):"";return r.path==="/tickets"&&y===x}return(x,y)=>{const j=yt("router-link");return a(),h("div",Wn,[s("div",Un,[s("div",qn,[B(d(re),{component:d(Oo),size:24},null,8,["component"])]),y[1]||(y[1]=s("div",{class:"brand-text"},[s("div",{class:"brand-name"},"BugFlow"),s("div",{class:"brand-sub"},"禅道工单 · Worker 管控")],-1))]),s("nav",Yn,[(a(!0),h(te,null,Ae(u.value,b=>(a(),M(j,{key:b.to,to:b.to,class:fe(["nav-item",{active:b.active}]),onClick:y[0]||(y[0]=T=>o("navigate"))},{default:U(()=>[B(d(re),{component:b.icon,size:18},null,8,["component"]),s("span",Vn,X(b.label),1),b.badge>0?(a(),h("span",{key:0,class:fe(["nav-badge",{danger:b.danger}])},X(b.badge>99?"99+":b.badge),3)):$e("",!0)]),_:2},1032,["to","class"]))),128))]),y[2]||(y[2]=s("div",{class:"section-title"},"工单状态分布",-1)),s("div",Xn,[(a(!0),h(te,null,Ae(g.value,b=>(a(),h("button",{key:b.key,class:fe(["status-item",{active:m(b.key)}]),type:"button",onClick:T=>_(b.key)},[s("span",{class:"bf-dot",style:ee({background:b.color})},null,4),s("span",Zn,X(b.label),1),s("span",{class:"count",style:ee({color:b.count?b.color:void 0})},X(b.count),5)],10,Gn))),128))]),s("div",Jn,[s("div",Qn,[s("span",{class:fe(["bf-dot",{pulse:d(n).syncStatus.running}]),style:ee({background:d(n).syncStatus.running?"#3b82f6":d(n).syncStatus.last_run?.status==="failed"?"#ef4444":d(n).syncStatus.last_run?.status==="warning"?"#f59e0b":"#10b981"})},null,6),s("span",null,X(d(n).syncStatus.running?"禅道同步中…":d(n).syncStatus.last_run?"禅道同步 "+d(n).syncStatus.last_run.status:"尚未同步"),1)]),s("div",er,"BugFlow v"+X(d(n).version)+" · "+X(d(i).user?.username||"admin"),1)])])}}}),st=kt(tr,[["__scopeId","data-v-d8978db2"]]),or={class:"bf-layout"},nr={class:"bf-sidebar desktop"},rr={class:"drawer-sidebar"},ir={class:"bf-main"},ar={class:"bf-topbar"},sr={class:"search-wrap"},lr={class:"sync-pill"},dr={class:"sync-text"},cr={class:"icon-btn",type:"button","aria-label":"通知"},ur={class:"notif-panel"},fr={class:"notif-head"},pr={class:"notif-title"},hr={key:0,class:"unread-pill"},mr={class:"notif-list"},vr={key:0,class:"notif-loading"},br={key:1,class:"notif-empty"},gr=["onClick"],wr={class:"notif-body"},yr={class:"notif-item-title"},kr={class:"t"},xr={key:0,class:"notif-item-body"},Sr={class:"notif-time"},_r={class:"notif-foot"},Cr={class:"notif-switch"},$r={class:"icon-btn",type:"button","aria-label":"切换主题"},zr={class:"user-btn",type:"button"},Rr={class:"avatar"},Nr={class:"uname"},Pr=D({__name:"MainLayout",setup(e){const t=vt(),o=bt(),n=gt(),i=wt(),r=zo(),f=$o(),g=I(!1),u=I(typeof n.query.q=="string"?n.query.q:""),_=I(!1),m=I(!1),x=I(!1);let y;pe(()=>n.query.q,c=>{typeof c=="string"&&c!==u.value&&(u.value=c),!c&&u.value&&(u.value="")});function j(c){u.value=c,window.clearTimeout(y),y=window.setTimeout(()=>{const l={};n.query.status&&typeof n.query.status=="string"&&(l.status=n.query.status),c.trim()&&(l.q=c.trim()),i.push({path:"/tickets",query:l})},450)}function b(){window.clearTimeout(y);const c={};n.query.status&&typeof n.query.status=="string"&&(c.status=n.query.status),u.value.trim()&&(c.q=u.value.trim()),i.push({path:"/tickets",query:c})}const T=k(()=>{const c=t.syncStatus;if(c.running)return"同步中…";const l=c.last_run;if(!l)return"尚未同步";const O=et(l.finished_at||l.started_at);return l.status==="failed"?`同步失败 · ${O}`:l.status==="warning"?`同步有告警 · ${O}`:l.status==="running"?"同步中…":`已同步 · ${O}`}),K=k(()=>{const c=t.syncStatus;if(c.running)return"#3b82f6";const l=c.last_run?.status;return l==="failed"?"#ef4444":l==="warning"?"#f59e0b":l==="success"?"#10b981":"#94a3b8"}),V=k(()=>{const c=t.syncStatus.last_run;if(!c)return"尚未执行禅道同步";const l=[`最近同步：${c.trigger==="manual"?"手动":"自动"} · ${Ro(c.finished_at||c.started_at)}`,`状态：${c.status}，新增 ${c.added}，更新 ${c.updated}`];return c.errors&&l.push(`错误/告警：${c.errors}`),l.join(`
`)});async function Y(){if(!(m.value||t.syncStatus.running)){m.value=!0;try{const l=(await fo("/sync/run",{method:"POST",body:{}})).run;l?.status==="failed"?r.error(`同步失败：${l.errors||"未知错误"}`):l?.status==="warning"?r.warning(`同步完成（有告警）：新增 ${l.added}，更新 ${l.updated}${l.errors?"；"+l.errors:""}`):r.success(`同步完成：新增 ${l?.added??0}，更新 ${l?.updated??0}`),await t.fetchOverview()}catch(c){const l=c instanceof Ze?c.message:"同步请求失败";r.error(l)}finally{m.value=!1}}}async function Z(c){if(_.value=c,c){x.value=!0;try{await t.loadNotifications()}catch{}finally{x.value=!1}}}async function J(c){try{c.read_at||await t.markRead(c.id)}catch{}_.value=!1,c.ticket_id?i.push(`/tickets/${c.ticket_id}`):i.push("/notifications")}async function oe(){try{await t.markAllRead(),r.success("已全部标记为已读")}catch(c){r.error(c instanceof Ze?c.message:"操作失败")}}async function S(c){if(!c){t.setBrowserNotify(!1);return}await t.enableBrowserNotify()?r.success("已开启浏览器通知（新事件到达时提醒）"):(t.setBrowserNotify(!1),r.warning("浏览器未授予通知权限，无法开启桌面通知"))}const L=k(()=>t.themeMode==="dark"?it:t.themeMode==="light"?at:rt),W=[{label:"跟随系统",key:"system",icon:rt},{label:"浅色模式",key:"light",icon:at},{label:"深色模式",key:"dark",icon:it}];function P(c){t.setThemeMode(c)}const $=[{label:"修改密码",key:"password",icon:En},{label:"退出登录",key:"logout",icon:An}];function A(c){if(c==="password"){i.push({path:"/settings",query:{section:"account"}});return}c==="logout"&&f.warning({title:"退出登录",content:"确定要退出当前账号吗？",positiveText:"退出",negativeText:"取消",onPositiveClick:async()=>{await o.logout(),t.closeSSE(),i.push("/login")}})}return ct(()=>{t.fetchMeta(),t.fetchOverview()}),(c,l)=>{const O=yt("router-view");return a(),h("div",or,[s("aside",nr,[B(st)]),B(d(Pn),{show:g.value,"onUpdate:show":l[1]||(l[1]=w=>g.value=w),placement:"left",width:268,class:"mobile-drawer"},{default:U(()=>[B(d(Bn),{"body-content-style":"padding:0;background:var(--bf-sidebar-bg)"},{default:U(()=>[s("div",rr,[B(st,{onNavigate:l[0]||(l[0]=w=>g.value=!1)})])]),_:1})]),_:1},8,["show"]),s("div",ir,[s("header",ar,[B(d(Se),{class:"mobile-menu",quaternary:"",circle:"",onClick:l[2]||(l[2]=w=>g.value=!0)},{icon:U(()=>[B(d(re),{component:d(Fn)},null,8,["component"])]),_:1}),s("div",sr,[B(d(yo),{value:u.value,round:"",clearable:"",placeholder:"搜索 Bug 编号、标题、slug…","onUpdate:value":j,onKeyup:co(b,["enter"])},{prefix:U(()=>[B(d(re),{component:d(Do)},null,8,["component"])]),_:1},8,["value"])]),l[9]||(l[9]=s("div",{class:"topbar-spacer"},null,-1)),B(d(en),{trigger:"hover",placement:"bottom",style:{maxWidth:"420px",whiteSpace:"pre-wrap"}},{trigger:U(()=>[s("div",lr,[s("span",{class:fe(["bf-dot",{pulse:d(t).syncStatus.running||m.value}]),style:ee({background:K.value})},null,6),s("span",dr,X(T.value),1)])]),default:U(()=>[be(" "+X(V.value),1)]),_:1}),B(d(Se),{size:"small",secondary:"",loading:m.value||d(t).syncStatus.running,onClick:Y},{icon:U(()=>[B(d(re),{component:d(jn)},null,8,["component"])]),default:U(()=>[l[4]||(l[4]=be(" 立即同步 ",-1))]),_:1},8,["loading"]),B(d(qe),{show:_.value,trigger:"click",placement:"bottom-end",width:390,style:{padding:"0"},"onUpdate:show":Z},{trigger:U(()=>[s("button",cr,[B(d(Xo),{value:d(t).unread,max:99,show:d(t).unread>0,offset:[-2,4]},{default:U(()=>[B(d(re),{component:d(xt),size:21},null,8,["component"])]),_:1},8,["value","show"])])]),default:U(()=>[s("div",ur,[s("div",fr,[s("div",pr,[l[5]||(l[5]=be(" 通知中心 ",-1)),d(t).unread>0?(a(),h("span",hr,X(d(t).unread)+" 未读",1)):$e("",!0)]),B(d(Se),{text:"",size:"small",disabled:d(t).unread===0,onClick:oe},{icon:U(()=>[B(d(re),{component:d(Ao)},null,8,["component"])]),default:U(()=>[l[6]||(l[6]=be(" 全部已读 ",-1))]),_:1},8,["disabled"])]),s("div",mr,[x.value?(a(),h("div",vr,[B(d(No),{size:"small"})])):d(t).notifications.length===0?(a(),h("div",br,[B(d(wo),{description:"暂无通知",size:"small"})])):$e("",!0),(a(!0),h(te,null,Ae(d(t).notifications.slice(0,12),w=>(a(),h("button",{key:w.id,type:"button",class:fe(["notif-item",{unread:!w.read_at}]),onClick:F=>J(w)},[s("span",{class:"bf-dot",style:ee({background:d(_e)(w.type).color,marginTop:"6px"})},null,4),s("div",wr,[s("div",yr,[s("span",{class:"bf-chip",style:ee({background:d(_e)(w.type).color+"22",color:d(_e)(w.type).color})},X(d(_e)(w.type).label),5),s("span",kr,X(w.title),1)]),w.body?(a(),h("div",xr,X(w.body),1)):$e("",!0),s("div",Sr,X(d(et)(w.created_at)),1)])],10,gr))),128))]),s("div",_r,[s("div",Cr,[l[7]||(l[7]=s("span",null,"浏览器桌面通知",-1)),B(d(Po),{size:"small",value:d(t).browserNotifyEnabled,"onUpdate:value":S},null,8,["value"])]),B(d(Se),{text:"",size:"small",onClick:l[3]||(l[3]=w=>{_.value=!1,d(i).push("/notifications")})},{default:U(()=>[...l[8]||(l[8]=[be("查看全部 →",-1)])]),_:1})])])]),_:1},8,["show"]),B(d(nt),{trigger:"click",options:W,onSelect:P},{default:U(()=>[s("button",$r,[B(d(re),{component:L.value,size:20},null,8,["component"])])]),_:1}),B(d(nt),{trigger:"click",options:$,onSelect:A},{default:U(()=>[s("button",zr,[s("span",Rr,X((d(o).user?.username||"A").slice(0,1).toUpperCase()),1),s("span",Nr,X(d(o).user?.username||"admin"),1),B(d(re),{component:d(Fo),size:14},null,8,["component"])])]),_:1})]),s("main",{class:fe(["bf-content",{"bf-content--fixed":d(n).name==="tickets"}])},[B(O,null,{default:U(({Component:w})=>[B(we,{name:"fade-slide",mode:"out-in"},{default:U(()=>[(a(),M(uo(w)))]),_:2},1024)]),_:1})],2)])])}}}),Gr=kt(Pr,[["__scopeId","data-v-2faea524"]]);export{Gr as default};
