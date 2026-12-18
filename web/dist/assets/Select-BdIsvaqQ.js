import{b as At,d as Co,e as nt,i as xt,E as yo,f as wo,h as Ue,j as xo,P as ko,g as Ft,u as yt,B as So,V as Ro,a as Fo,c as To}from"./create-CADlIg09.js";import{ag as $e,J as E,m as I,ah as lt,d as me,ae as kt,a9 as we,ab as Te,bh as Tt,bi as Wt,e as Ge,bj as zo,bk as Po,bc as wt,aW as je,G as re,E as St,bl as Io,R as Mo,bm as Oo,bn as J,L as W,N as ne,O as N,am as Be,K as he,U as ze,a_ as rt,o as u,c as x,I as R,H as P,b as ve,i as Z,aG as Bo,W as qe,X as at,Y as Rt,Z as st,a3 as zt,ao as pe,a2 as le,bo as Le,aa as $o,bp as gt,x as _e,C as Lt,a4 as Nt,ac as We,aR as bt,aS as _o,V as Dt,S as Ht,bq as Eo,F as ue,as as Ao,$ as Wo,br as Lo,bs as No,bt as Do,aw as Ho,f as Vo,ad as Fe,a$ as Ko,aB as jo,b6 as Uo,bu as qo,aq as Go,ar as Xo,ay as Pt,bv as Yo}from"./index-Bo4cb6s7.js";import{S as Jo,u as Zo}from"./Input-SIUSjibG.js";import{u as It}from"./use-merged-state-B64L_r8c.js";import{v as Qo}from"./format-riieWqrb.js";function Mt(e){return e&-e}class Vt{constructor(t,o){this.l=t,this.min=o;const c=new Array(t+1);for(let r=0;r<t+1;++r)c[r]=0;this.ft=c}add(t,o){if(o===0)return;const{l:c,ft:r}=this;for(t+=1;t<=c;)r[t]+=o,t+=Mt(t)}get(t){return this.sum(t+1)-this.sum(t)}sum(t){if(t===void 0&&(t=this.l),t<=0)return 0;const{ft:o,min:c,l:r}=this;if(t>r)throw new Error("[FinweckTree.sum]: `i` is larger than length.");let a=t*c;for(;t>0;)a+=o[t],t-=Mt(t);return a}getBound(t){let o=0,c=this.l;for(;c>o;){const r=Math.floor((o+c)/2),a=this.sum(r);if(a>t){c=r;continue}else if(a<t){if(o===r)return this.sum(o+1)<=t?o+1:r;o=r}else return r}return o}}let ot;function en(){return typeof document>"u"?!1:(ot===void 0&&("matchMedia"in window?ot=window.matchMedia("(pointer:coarse)").matches:ot=!1),ot)}let pt;function Ot(){return typeof document>"u"?1:(pt===void 0&&(pt="chrome"in window?window.devicePixelRatio:1),pt)}const Kt="VVirtualListXScroll";function tn({columnsRef:e,renderColRef:t,renderItemWithColsRef:o}){const c=I(0),r=I(0),a=E(()=>{const v=e.value;if(v.length===0)return null;const m=new Vt(v.length,0);return v.forEach((w,B)=>{m.add(B,w.width)}),m}),d=$e(()=>{const v=a.value;return v!==null?Math.max(v.getBound(r.value)-1,0):0}),n=v=>{const m=a.value;return m!==null?m.sum(v):0},g=$e(()=>{const v=a.value;return v!==null?Math.min(v.getBound(r.value+c.value)+1,e.value.length-1):0});return lt(Kt,{startIndexRef:d,endIndexRef:g,columnsRef:e,renderColRef:t,renderItemWithColsRef:o,getLeft:n}),{listWidthRef:c,scrollLeftRef:r}}const Bt=me({name:"VirtualListRow",props:{index:{type:Number,required:!0},item:{type:Object,required:!0}},setup(){const{startIndexRef:e,endIndexRef:t,columnsRef:o,getLeft:c,renderColRef:r,renderItemWithColsRef:a}=kt(Kt);return{startIndex:e,endIndex:t,columns:o,renderCol:r,renderItemWithCols:a,getLeft:c}},render(){const{startIndex:e,endIndex:t,columns:o,renderCol:c,renderItemWithCols:r,getLeft:a,item:d}=this;if(r!=null)return r({itemIndex:this.index,startColIndex:e,endColIndex:t,allColumns:o,item:d,getLeft:a});if(c!=null){const n=[];for(let g=e;g<=t;++g){const v=o[g];n.push(c({column:v,left:a(g),item:d}))}return n}return null}}),on=nt(".v-vl",{maxHeight:"inherit",height:"100%",overflow:"auto",minWidth:"1px"},[nt("&:not(.v-vl--show-scrollbar)",{scrollbarWidth:"none"},[nt("&::-webkit-scrollbar, &::-webkit-scrollbar-track-piece, &::-webkit-scrollbar-thumb",{width:0,height:0,display:"none"})])]),nn=me({name:"VirtualList",inheritAttrs:!1,props:{showScrollbar:{type:Boolean,default:!0},columns:{type:Array,default:()=>[]},renderCol:Function,renderItemWithCols:Function,items:{type:Array,default:()=>[]},itemSize:{type:Number,required:!0},itemResizable:Boolean,itemsStyle:[String,Object],visibleItemsTag:{type:[String,Object],default:"div"},visibleItemsProps:Object,ignoreItemResize:Boolean,onScroll:Function,onWheel:Function,onResize:Function,defaultScrollKey:[Number,String],defaultScrollIndex:Number,keyField:{type:String,default:"key"},paddingTop:{type:[Number,String],default:0},paddingBottom:{type:[Number,String],default:0}},setup(e){const t=Wt();on.mount({id:"vueuc/virtual-list",head:!0,anchorMetaName:At,ssr:t}),Ge(()=>{const{defaultScrollIndex:h,defaultScrollKey:p}=e;h!=null?T({index:h}):p!=null&&T({key:p})});let o=!1,c=!1;zo(()=>{if(o=!1,!c){c=!0;return}T({top:S.value,left:d.value})}),Po(()=>{o=!0,c||(c=!0)});const r=$e(()=>{if(e.renderCol==null&&e.renderItemWithCols==null||e.columns.length===0)return;let h=0;return e.columns.forEach(p=>{h+=p.width}),h}),a=E(()=>{const h=new Map,{keyField:p}=e;return e.items.forEach((A,$)=>{h.set(A[p],$)}),h}),{scrollLeftRef:d,listWidthRef:n}=tn({columnsRef:re(e,"columns"),renderColRef:re(e,"renderCol"),renderItemWithColsRef:re(e,"renderItemWithCols")}),g=I(null),v=I(void 0),m=new Map,w=E(()=>{const{items:h,itemSize:p,keyField:A}=e,$=new Vt(h.length,p);return h.forEach((Y,G)=>{const V=Y[A],ee=m.get(V);ee!==void 0&&$.add(G,ee)}),$}),B=I(0),S=I(0),C=$e(()=>Math.max(w.value.getBound(S.value-wt(e.paddingTop))-1,0)),b=E(()=>{const{value:h}=v;if(h===void 0)return[];const{items:p,itemSize:A}=e,$=C.value,Y=Math.min($+Math.ceil(h/A+1),p.length-1),G=[];for(let V=$;V<=Y;++V)G.push(p[V]);return G}),T=(h,p)=>{if(typeof h=="number"){D(h,p,"auto");return}const{left:A,top:$,index:Y,key:G,position:V,behavior:ee,debounce:q=!0}=h;if(A!==void 0||$!==void 0)D(A,$,ee);else if(Y!==void 0)M(Y,ee,q);else if(G!==void 0){const fe=a.value.get(G);fe!==void 0&&M(fe,ee,q)}else V==="bottom"?D(0,Number.MAX_SAFE_INTEGER,ee):V==="top"&&D(0,0,ee)};let k,y=null;function M(h,p,A){const $=g.value;if($==null)return;const{value:Y}=w,G=Y.sum(h)+wt(e.paddingTop);if(!A)$.scrollTo({left:0,top:G,behavior:p});else{k=h,y!==null&&window.clearTimeout(y),y=window.setTimeout(()=>{k=void 0,y=null},16);const{scrollTop:V,offsetHeight:ee}=$;if(G>V){const q=Y.get(h);G+q<=V+ee||$.scrollTo({left:0,top:G+q-ee,behavior:p})}else $.scrollTo({left:0,top:G,behavior:p})}}function D(h,p,A){const $=g.value;$?.scrollTo({left:h,top:p,behavior:A})}function H(h,p){var A,$,Y;if(o||e.ignoreItemResize||j(p.target))return;const{value:G}=w,V=a.value.get(h),ee=G.get(V),q=(Y=($=(A=p.borderBoxSize)===null||A===void 0?void 0:A[0])===null||$===void 0?void 0:$.blockSize)!==null&&Y!==void 0?Y:p.contentRect.height;if(q===ee)return;q-e.itemSize===0?m.delete(h):m.set(h,q-e.itemSize);const ce=q-ee;if(ce===0)return;G.add(V,ce);const s=g.value;if(s!=null){if(k===void 0){const O=G.sum(V);s.scrollTop>O&&s.scrollBy(0,ce)}else if(V<k)s.scrollBy(0,ce);else if(V===k){const O=G.sum(V);q+O>s.scrollTop+s.offsetHeight&&s.scrollBy(0,ce)}oe()}B.value++}const L=!en();let Q=!1;function te(h){var p;(p=e.onScroll)===null||p===void 0||p.call(e,h),(!L||!Q)&&oe()}function ae(h){var p;if((p=e.onWheel)===null||p===void 0||p.call(e,h),L){const A=g.value;if(A!=null){if(h.deltaX===0&&(A.scrollTop===0&&h.deltaY<=0||A.scrollTop+A.offsetHeight>=A.scrollHeight&&h.deltaY>=0))return;h.preventDefault(),A.scrollTop+=h.deltaY/Ot(),A.scrollLeft+=h.deltaX/Ot(),oe(),Q=!0,Co(()=>{Q=!1})}}}function se(h){if(o||j(h.target))return;if(e.renderCol==null&&e.renderItemWithCols==null){if(h.contentRect.height===v.value)return}else if(h.contentRect.height===v.value&&h.contentRect.width===n.value)return;v.value=h.contentRect.height,n.value=h.contentRect.width;const{onResize:p}=e;p!==void 0&&p(h)}function oe(){const{value:h}=g;h!=null&&(S.value=h.scrollTop,d.value=h.scrollLeft)}function j(h){let p=h;for(;p!==null;){if(p.style.display==="none")return!0;p=p.parentElement}return!1}return{listHeight:v,listStyle:{overflow:"auto"},keyToIndex:a,itemsStyle:E(()=>{const{itemResizable:h}=e,p=je(w.value.sum());return B.value,[e.itemsStyle,{boxSizing:"content-box",width:je(r.value),height:h?"":p,minHeight:h?p:"",paddingTop:je(e.paddingTop),paddingBottom:je(e.paddingBottom)}]}),visibleItemsStyle:E(()=>(B.value,{transform:`translateY(${je(w.value.sum(C.value))})`})),viewportItems:b,listElRef:g,itemsElRef:I(null),scrollTo:T,handleListResize:se,handleListScroll:te,handleListWheel:ae,handleItemResize:H}},render(){const{itemResizable:e,keyField:t,keyToIndex:o,visibleItemsTag:c}=this;return we(Tt,{onResize:this.handleListResize},{default:()=>{var r,a;return we("div",Te(this.$attrs,{class:["v-vl",this.showScrollbar&&"v-vl--show-scrollbar"],onScroll:this.handleListScroll,onWheel:this.handleListWheel,ref:"listElRef"}),[this.items.length!==0?we("div",{ref:"itemsElRef",class:"v-vl-items",style:this.itemsStyle},[we(c,Object.assign({class:"v-vl-visible-items",style:this.visibleItemsStyle},this.visibleItemsProps),{default:()=>{const{renderCol:d,renderItemWithCols:n}=this;return this.viewportItems.map(g=>{const v=g[t],m=o.get(v),w=d!=null?we(Bt,{index:m,item:g}):void 0,B=n!=null?we(Bt,{index:m,item:g}):void 0,S=this.$slots.default({item:g,renderedCols:w,renderedItemWithCols:B,index:m})[0];return e?we(Tt,{key:v,onResize:C=>this.handleItemResize(v,C)},{default:()=>S}):(S.key=v,S)})}})]):(a=(r=this.$slots).empty)===null||a===void 0?void 0:a.call(r)])}})}}),ke="v-hidden",ln=nt("[v-hidden]",{display:"none!important"}),$t=me({name:"Overflow",props:{getCounter:Function,getTail:Function,updateCounter:Function,onUpdateCount:Function,onUpdateOverflow:Function},setup(e,{slots:t}){const o=I(null),c=I(null);function r(d){const{value:n}=o,{getCounter:g,getTail:v}=e;let m;if(g!==void 0?m=g():m=c.value,!n||!m)return;m.hasAttribute(ke)&&m.removeAttribute(ke);const{children:w}=n;if(d.showAllItemsBeforeCalculate)for(const M of w)M.hasAttribute(ke)&&M.removeAttribute(ke);const B=n.offsetWidth,S=[],C=t.tail?v?.():null;let b=C?C.offsetWidth:0,T=!1;const k=n.children.length-(t.tail?1:0);for(let M=0;M<k-1;++M){if(M<0)continue;const D=w[M];if(T){D.hasAttribute(ke)||D.setAttribute(ke,"");continue}else D.hasAttribute(ke)&&D.removeAttribute(ke);const H=D.offsetWidth;if(b+=H,S[M]=H,b>B){const{updateCounter:L}=e;for(let Q=M;Q>=0;--Q){const te=k-1-Q;L!==void 0?L(te):m.textContent=`${te}`;const ae=m.offsetWidth;if(b-=S[Q],b+ae<=B||Q===0){T=!0,M=Q-1,C&&(M===-1?(C.style.maxWidth=`${B-ae}px`,C.style.boxSizing="border-box"):C.style.maxWidth="");const{onUpdateCount:se}=e;se&&se(te);break}}}}const{onUpdateOverflow:y}=e;T?y!==void 0&&y(!0):(y!==void 0&&y(!1),m.setAttribute(ke,""))}const a=Wt();return ln.mount({id:"vueuc/overflow",head:!0,anchorMetaName:At,ssr:a}),Ge(()=>r({showAllItemsBeforeCalculate:!1})),{selfRef:o,counterRef:c,sync:r}},render(){const{$slots:e}=this;return St(()=>this.sync({showAllItemsBeforeCalculate:!1})),we("div",{class:"v-overflow",ref:"selfRef"},[Io(e,"default"),e.counter?e.counter():we("span",{style:{display:"inline-block"},ref:"counterRef"}),e.tail?e.tail():null])}});function rn(e){const{textColor2:t,primaryColorHover:o,primaryColorPressed:c,primaryColor:r,infoColor:a,successColor:d,warningColor:n,errorColor:g,baseColor:v,borderColor:m,opacityDisabled:w,tagColor:B,closeIconColor:S,closeIconColorHover:C,closeIconColorPressed:b,borderRadiusSmall:T,fontSizeMini:k,fontSizeTiny:y,fontSizeSmall:M,fontSizeMedium:D,heightMini:H,heightTiny:L,heightSmall:Q,heightMedium:te,closeColorHover:ae,closeColorPressed:se,buttonColor2Hover:oe,buttonColor2Pressed:j,fontWeightStrong:h}=e;return{...Oo,closeBorderRadius:T,heightTiny:H,heightSmall:L,heightMedium:Q,heightLarge:te,borderRadius:T,opacityDisabled:w,fontSizeTiny:k,fontSizeSmall:y,fontSizeMedium:M,fontSizeLarge:D,fontWeightStrong:h,textColorCheckable:t,textColorHoverCheckable:t,textColorPressedCheckable:t,textColorChecked:v,colorCheckable:"#0000",colorHoverCheckable:oe,colorPressedCheckable:j,colorChecked:r,colorCheckedHover:o,colorCheckedPressed:c,border:`1px solid ${m}`,textColor:t,color:B,colorBordered:"rgb(250, 250, 252)",closeIconColor:S,closeIconColorHover:C,closeIconColorPressed:b,closeColorHover:ae,closeColorPressed:se,borderPrimary:`1px solid ${J(r,{alpha:.3})}`,textColorPrimary:r,colorPrimary:J(r,{alpha:.12}),colorBorderedPrimary:J(r,{alpha:.1}),closeIconColorPrimary:r,closeIconColorHoverPrimary:r,closeIconColorPressedPrimary:r,closeColorHoverPrimary:J(r,{alpha:.12}),closeColorPressedPrimary:J(r,{alpha:.18}),borderInfo:`1px solid ${J(a,{alpha:.3})}`,textColorInfo:a,colorInfo:J(a,{alpha:.12}),colorBorderedInfo:J(a,{alpha:.1}),closeIconColorInfo:a,closeIconColorHoverInfo:a,closeIconColorPressedInfo:a,closeColorHoverInfo:J(a,{alpha:.12}),closeColorPressedInfo:J(a,{alpha:.18}),borderSuccess:`1px solid ${J(d,{alpha:.3})}`,textColorSuccess:d,colorSuccess:J(d,{alpha:.12}),colorBorderedSuccess:J(d,{alpha:.1}),closeIconColorSuccess:d,closeIconColorHoverSuccess:d,closeIconColorPressedSuccess:d,closeColorHoverSuccess:J(d,{alpha:.12}),closeColorPressedSuccess:J(d,{alpha:.18}),borderWarning:`1px solid ${J(n,{alpha:.35})}`,textColorWarning:n,colorWarning:J(n,{alpha:.15}),colorBorderedWarning:J(n,{alpha:.12}),closeIconColorWarning:n,closeIconColorHoverWarning:n,closeIconColorPressedWarning:n,closeColorHoverWarning:J(n,{alpha:.12}),closeColorPressedWarning:J(n,{alpha:.18}),borderError:`1px solid ${J(g,{alpha:.23})}`,textColorError:g,colorError:J(g,{alpha:.1}),colorBorderedError:J(g,{alpha:.08}),closeIconColorError:g,closeIconColorHoverError:g,closeIconColorPressedError:g,closeColorHoverError:J(g,{alpha:.12}),closeColorPressedError:J(g,{alpha:.18})}}const an={name:"Tag",common:Mo,self:rn};var sn={color:Object,type:{type:String,default:"default"},round:Boolean,size:String,closable:Boolean,disabled:{type:Boolean,default:void 0}},cn=W("tag",`
 --n-close-margin: var(--n-close-margin-top) var(--n-close-margin-right) var(--n-close-margin-bottom) var(--n-close-margin-left);
 white-space: nowrap;
 position: relative;
 box-sizing: border-box;
 cursor: default;
 display: inline-flex;
 align-items: center;
 flex-wrap: nowrap;
 padding: var(--n-padding);
 border-radius: var(--n-border-radius);
 color: var(--n-text-color);
 background-color: var(--n-color);
 transition: 
 border-color .3s var(--n-bezier),
 background-color .3s var(--n-bezier),
 color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier),
 opacity .3s var(--n-bezier);
 line-height: 1;
 height: var(--n-height);
 font-size: var(--n-font-size);
`,[ne("strong",`
 font-weight: var(--n-font-weight-strong);
 `),N("border",`
 pointer-events: none;
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 border-radius: inherit;
 border: var(--n-border);
 transition: border-color .3s var(--n-bezier);
 `),N("icon",`
 display: flex;
 margin: 0 4px 0 0;
 color: var(--n-text-color);
 transition: color .3s var(--n-bezier);
 font-size: var(--n-avatar-size-override);
 `),N("avatar",`
 display: flex;
 margin: 0 6px 0 0;
 `),N("close",`
 margin: var(--n-close-margin);
 transition:
 background-color .3s var(--n-bezier),
 color .3s var(--n-bezier);
 `),ne("round",`
 padding: 0 calc(var(--n-height) / 3);
 border-radius: calc(var(--n-height) / 2);
 `,[N("icon",`
 margin: 0 4px 0 calc((var(--n-height) - 8px) / -2);
 `),N("avatar",`
 margin: 0 6px 0 calc((var(--n-height) - 8px) / -2);
 `),ne("closable",`
 padding: 0 calc(var(--n-height) / 4) 0 calc(var(--n-height) / 3);
 `)]),ne("icon, avatar",[ne("round",`
 padding: 0 calc(var(--n-height) / 3) 0 calc(var(--n-height) / 2);
 `)]),ne("disabled",`
 cursor: not-allowed !important;
 opacity: var(--n-opacity-disabled);
 `),ne("checkable",`
 cursor: pointer;
 box-shadow: none;
 color: var(--n-text-color-checkable);
 background-color: var(--n-color-checkable);
 `,[Be("disabled",[he("&:hover","background-color: var(--n-color-hover-checkable);",[Be("checked","color: var(--n-text-color-hover-checkable);")]),he("&:active","background-color: var(--n-color-pressed-checkable);",[Be("checked","color: var(--n-text-color-pressed-checkable);")])]),ne("checked",`
 color: var(--n-text-color-checked);
 background-color: var(--n-color-checked);
 `,[Be("disabled",[he("&:hover","background-color: var(--n-color-checked-hover);"),he("&:active","background-color: var(--n-color-checked-pressed);")])])])]);const dn=["onClick","onMouseenter","onMouseleave"],un={...ze.props,...sn,bordered:{type:Boolean,default:void 0},checked:Boolean,checkable:Boolean,strong:Boolean,triggerClickOnClose:Boolean,onClose:[Array,Function],onMouseenter:Function,onMouseleave:Function,"onUpdate:checked":Function,onUpdateChecked:Function,internalCloseFocusable:{type:Boolean,default:!0},internalCloseIsButtonTag:{type:Boolean,default:!0},onCheckedChange:Function},hn=$o("n-tag");var mt=me({name:"Tag",props:un,slots:Object,setup(e){const t=I(null),{mergedBorderedRef:o,mergedClsPrefixRef:c,inlineThemeDisabled:r,mergedRtlRef:a,mergedComponentPropsRef:d}=at(e),n=E(()=>e.size||d?.value?.Tag?.size||"medium"),g=ze("Tag","-tag",cn,an,e,c);lt(hn,{roundRef:re(e,"round")});function v(){if(!e.disabled&&e.checkable){const{checked:b,onCheckedChange:T,onUpdateChecked:k,"onUpdate:checked":y}=e;k&&k(!b),y&&y(!b),T&&T(!b)}}function m(b){if(e.triggerClickOnClose||b.stopPropagation(),!e.disabled){const{onClose:T}=e;T&&pe(T,b)}}const w={setTextContent(b){const{value:T}=t;T&&(T.textContent=b)}},B=Rt("Tag",a,c),S=E(()=>{const{type:b,color:{color:T,textColor:k}={}}=e,y=n.value,{common:{cubicBezierEaseInOut:M},self:{padding:D,closeMargin:H,borderRadius:L,opacityDisabled:Q,textColorCheckable:te,textColorHoverCheckable:ae,textColorPressedCheckable:se,textColorChecked:oe,colorCheckable:j,colorHoverCheckable:h,colorPressedCheckable:p,colorChecked:A,colorCheckedHover:$,colorCheckedPressed:Y,closeBorderRadius:G,fontWeightStrong:V,[le("colorBordered",b)]:ee,[le("closeSize",y)]:q,[le("closeIconSize",y)]:fe,[le("fontSize",y)]:ce,[le("height",y)]:s,[le("color",b)]:O,[le("textColor",b)]:ge,[le("border",b)]:Se,[le("closeIconColor",b)]:xe,[le("closeIconColorHover",b)]:be,[le("closeIconColorPressed",b)]:de,[le("closeColorHover",b)]:Re,[le("closeColorPressed",b)]:Ce}}=g.value,ye=Le(H);return{"--n-font-weight-strong":V,"--n-avatar-size-override":`calc(${s} - 8px)`,"--n-bezier":M,"--n-border-radius":L,"--n-border":Se,"--n-close-icon-size":fe,"--n-close-color-pressed":Ce,"--n-close-color-hover":Re,"--n-close-border-radius":G,"--n-close-icon-color":xe,"--n-close-icon-color-hover":be,"--n-close-icon-color-pressed":de,"--n-close-icon-color-disabled":xe,"--n-close-margin-top":ye.top,"--n-close-margin-right":ye.right,"--n-close-margin-bottom":ye.bottom,"--n-close-margin-left":ye.left,"--n-close-size":q,"--n-color":T||(o.value?ee:O),"--n-color-checkable":j,"--n-color-checked":A,"--n-color-checked-hover":$,"--n-color-checked-pressed":Y,"--n-color-hover-checkable":h,"--n-color-pressed-checkable":p,"--n-font-size":ce,"--n-height":s,"--n-opacity-disabled":Q,"--n-padding":D,"--n-text-color":k||ge,"--n-text-color-checkable":te,"--n-text-color-checked":oe,"--n-text-color-hover-checkable":ae,"--n-text-color-pressed-checkable":se}}),C=r?st("tag",E(()=>{let b="";const{type:T,color:{color:k,textColor:y}={}}=e;return b+=T[0],b+=n.value[0],k&&(b+=`a${zt(k)}`),y&&(b+=`b${zt(y)}`),o.value&&(b+="c"),b}),S,e):void 0;return{...w,rtlEnabled:B,mergedClsPrefix:c,contentRef:t,mergedBordered:o,handleClick:v,handleCloseClick:m,cssVars:r?void 0:S,themeClass:C?.themeClass,onRender:C?.onRender}},render(){const{mergedClsPrefix:e,rtlEnabled:t,closable:o,color:{borderColor:c}={},round:r,onRender:a,$slots:d}=this;a?.();const n=rt(d.avatar,v=>v&&(u(),x("div",{class:P(`${e}-tag__avatar`)},[R(()=>v)],2))),g=rt(d.icon,v=>v&&(u(),x("div",{class:P(`${e}-tag__icon`)},[R(()=>v)],2)));return u(),x("div",{class:P([`${e}-tag`,this.themeClass,{[`${e}-tag--rtl`]:t,[`${e}-tag--strong`]:this.strong,[`${e}-tag--disabled`]:this.disabled,[`${e}-tag--checkable`]:this.checkable,[`${e}-tag--checked`]:this.checkable&&this.checked,[`${e}-tag--round`]:r,[`${e}-tag--avatar`]:n,[`${e}-tag--icon`]:g,[`${e}-tag--closable`]:o}]),style:qe(this.cssVars),onClick:this.handleClick,onMouseenter:this.onMouseenter,onMouseleave:this.onMouseleave},[R(()=>g||n),ve("span",{class:P(`${e}-tag__content`),ref:"contentRef"},[R(()=>this.$slots.default?.())],2),!this.checkable&&o?(u(),Z(Bo,{key:0,clsPrefix:e,class:P(`${e}-tag__close`),disabled:this.disabled,onClick:this.handleCloseClick,focusable:this.internalCloseFocusable,round:r,isButtonTag:this.internalCloseIsButtonTag,absolute:!0},null,8,["clsPrefix","class","disabled","onClick","focusable","round","isButtonTag"])):R(()=>null),!this.checkable&&this.mergedBordered?(u(),x("div",{key:2,class:P(`${e}-tag__border`),style:qe({borderColor:c})},null,6)):R(()=>null)],46,dn)}});function jt(e,t){t&&(Ge(()=>{const{value:o}=e;o&&gt.registerHandler(o,t)}),_e(e,(o,c)=>{c&&gt.unregisterHandler(c)},{deep:!1}),Lt(()=>{const{value:o}=e;o&&gt.unregisterHandler(o)}))}var fn=me({props:{onFocus:Function,onBlur:Function},setup(e){return()=>(()=>{const t=Nt("d16ead82505dc285");return u(),x("div",{style:"width: 0; height: 0",tabindex:0,onFocus:t[0]||(t[0]=o=>e.onFocus?.(o)),onBlur:t[1]||(t[1]=o=>e.onBlur?.(o))},null,32)})()}}),vn=fn,_t=me({name:"NBaseSelectGroupHeader",props:{clsPrefix:{type:String,required:!0},tmNode:{type:Object,required:!0}},setup(){const{renderLabelRef:e,renderOptionRef:t,labelFieldRef:o,nodePropsRef:c}=kt(xt);return{labelField:o,nodeProps:c,renderLabel:e,renderOption:t}},render(){const{clsPrefix:e,renderLabel:t,renderOption:o,nodeProps:c,tmNode:{rawNode:r}}=this,a=c?.(r),d=t?t(r,!1):We(r[this.labelField],r,!1),n=(u(),x("div",Te(a,{class:[`${e}-base-select-group-header`,a?.class]}),[R(()=>d)],16));return r.render?r.render({node:n,option:r}):o?o({node:n,option:r,selected:!1}):n}}),gn=me({name:"Checkmark",render(){return(()=>{const e=Nt("3c84eac8ae4e1f96");return e[0]||(e[0]=ve("svg",{xmlns:"http://www.w3.org/2000/svg",viewBox:"0 0 16 16"},[ve("g",{fill:"none"},[ve("path",{d:"M14.046 3.486a.75.75 0 0 1-.032 1.06l-7.93 7.474a.85.85 0 0 1-1.188-.022l-2.68-2.72a.75.75 0 1 1 1.068-1.053l2.234 2.267l7.468-7.038a.75.75 0 0 1 1.06.032z",fill:"currentColor"})])],-1))})()}});const bn=["onClick","onMouseenter","onMousemove"];function pn(e,t){return u(),Z(Dt,{name:"fade-in-scale-up-transition"},{default:()=>e?(u(),Z(_o,{key:1,clsPrefix:t,class:P(`${t}-base-select-option__check`)},{default:()=>we(gn)},1032,["clsPrefix","class"])):null},1024)}var Et=me({name:"NBaseSelectOption",props:{clsPrefix:{type:String,required:!0},tmNode:{type:Object,required:!0}},setup(e){const{valueRef:t,pendingTmNodeRef:o,multipleRef:c,valueSetRef:r,renderLabelRef:a,renderOptionRef:d,labelFieldRef:n,valueFieldRef:g,showCheckmarkRef:v,nodePropsRef:m,handleOptionClick:w,handleOptionMouseEnter:B}=kt(xt),S=$e(()=>{const{value:k}=o;return k?e.tmNode.key===k.key:!1});function C(k){const{tmNode:y}=e;y.disabled||w(k,y)}function b(k){const{tmNode:y}=e;y.disabled||B(k,y)}function T(k){const{tmNode:y}=e,{value:M}=S;y.disabled||M||B(k,y)}return{multiple:c,isGrouped:$e(()=>{const{tmNode:k}=e,{parent:y}=k;return y&&y.rawNode.type==="group"}),showCheckmark:v,nodeProps:m,isPending:S,isSelected:$e(()=>{const{value:k}=t,{value:y}=c;if(k===null)return!1;const M=e.tmNode.rawNode[g.value];if(y){const{value:D}=r;return D.has(M)}else return k===M}),labelField:n,renderLabel:a,renderOption:d,handleMouseMove:T,handleMouseEnter:b,handleClick:C}},render(){const{clsPrefix:e,tmNode:{rawNode:t},isSelected:o,isPending:c,isGrouped:r,showCheckmark:a,nodeProps:d,renderOption:n,renderLabel:g,handleClick:v,handleMouseEnter:m,handleMouseMove:w}=this,B=pn(o,e),S=g?[g(t,o),a&&B]:[We(t[this.labelField],t,o),a&&B],C=d?.(t),b=(u(),x("div",Te(C,{class:[`${e}-base-select-option`,t.class,C?.class,{[`${e}-base-select-option--disabled`]:t.disabled,[`${e}-base-select-option--selected`]:o,[`${e}-base-select-option--grouped`]:r,[`${e}-base-select-option--pending`]:c,[`${e}-base-select-option--show-checkmark`]:a}],style:[C?.style||"",t.style||""],onClick:bt([v,C?.onClick]),onMouseenter:bt([m,C?.onMouseenter]),onMousemove:bt([w,C?.onMousemove])}),[ve("div",{class:P(`${e}-base-select-option__content`)},[R(()=>S)],2)],16,bn));return t.render?t.render({node:b,option:t,selected:o}):n?n({node:b,option:t,selected:o}):b}}),mn=W("base-select-menu",`
 line-height: 1.5;
 outline: none;
 z-index: 0;
 position: relative;
 border-radius: var(--n-border-radius);
 transition:
 background-color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier);
 background-color: var(--n-color);
`,[W("scrollbar",`
 max-height: var(--n-height);
 `),W("virtual-list",`
 max-height: var(--n-height);
 `),W("base-select-option",`
 min-height: var(--n-option-height);
 font-size: var(--n-option-font-size);
 display: flex;
 align-items: center;
 `,[N("content",`
 z-index: 1;
 white-space: nowrap;
 text-overflow: ellipsis;
 overflow: hidden;
 `)]),W("base-select-group-header",`
 min-height: var(--n-option-height);
 font-size: .93em;
 display: flex;
 align-items: center;
 `),W("base-select-menu-option-wrapper",`
 position: relative;
 width: 100%;
 `),N("loading, empty",`
 display: flex;
 padding: 12px 32px;
 flex: 1;
 justify-content: center;
 `),N("loading",`
 color: var(--n-loading-color);
 font-size: var(--n-loading-size);
 `),N("header",`
 padding: 8px var(--n-option-padding-left);
 font-size: var(--n-option-font-size);
 transition: 
 color .3s var(--n-bezier),
 border-color .3s var(--n-bezier);
 border-bottom: 1px solid var(--n-action-divider-color);
 color: var(--n-action-text-color);
 `),N("action",`
 padding: 8px var(--n-option-padding-left);
 font-size: var(--n-option-font-size);
 transition: 
 color .3s var(--n-bezier),
 border-color .3s var(--n-bezier);
 border-top: 1px solid var(--n-action-divider-color);
 color: var(--n-action-text-color);
 `),W("base-select-group-header",`
 position: relative;
 cursor: default;
 padding: var(--n-option-padding);
 color: var(--n-group-header-text-color);
 `),W("base-select-option",`
 cursor: pointer;
 position: relative;
 padding: var(--n-option-padding);
 transition:
 color .3s var(--n-bezier),
 opacity .3s var(--n-bezier);
 box-sizing: border-box;
 color: var(--n-option-text-color);
 opacity: 1;
 `,[ne("show-checkmark",`
 padding-right: calc(var(--n-option-padding-right) + 20px);
 `),he("&::before",`
 content: "";
 position: absolute;
 left: 4px;
 right: 4px;
 top: 0;
 bottom: 0;
 border-radius: var(--n-border-radius);
 transition: background-color .3s var(--n-bezier);
 `),he("&:active",`
 color: var(--n-option-text-color-pressed);
 `),ne("grouped",`
 padding-left: calc(var(--n-option-padding-left) * 1.5);
 `),ne("pending",[he("&::before",`
 background-color: var(--n-option-color-pending);
 `)]),ne("selected",`
 color: var(--n-option-text-color-active);
 `,[he("&::before",`
 background-color: var(--n-option-color-active);
 `),ne("pending",[he("&::before",`
 background-color: var(--n-option-color-active-pending);
 `)])]),ne("disabled",`
 cursor: not-allowed;
 `,[Be("selected",`
 color: var(--n-option-text-color-disabled);
 `),ne("selected",`
 opacity: var(--n-option-opacity-disabled);
 `)]),N("check",`
 font-size: 16px;
 position: absolute;
 right: calc(var(--n-option-padding-right) - 4px);
 top: calc(50% - 7px);
 color: var(--n-option-check-color);
 transition: color .3s var(--n-bezier);
 `,[Ht({enterScale:"0.5"})])])]);const Cn=["tabindex","onFocusin","onFocusout","onKeyup","onKeydown","onMousedown","onMouseenter","onMouseleave"];var yn=me({name:"InternalSelectMenu",props:{...ze.props,clsPrefix:{type:String,required:!0},scrollable:{type:Boolean,default:!0},treeMate:{type:Object,required:!0},multiple:Boolean,size:{type:String,default:"medium"},value:{type:[String,Number,Array],default:null},autoPending:Boolean,virtualScroll:{type:Boolean,default:!0},show:{type:Boolean,default:!0},labelField:{type:String,default:"label"},valueField:{type:String,default:"value"},loading:Boolean,focusable:Boolean,renderLabel:Function,renderOption:Function,nodeProps:Function,showCheckmark:{type:Boolean,default:!0},onMousedown:Function,onScroll:Function,onFocus:Function,onBlur:Function,onKeyup:Function,onKeydown:Function,onTabOut:Function,onMouseenter:Function,onMouseleave:Function,onResize:Function,resetMenuOnOptionsChange:{type:Boolean,default:!0},inlineThemeDisabled:Boolean,scrollbarProps:Object,onToggle:Function},setup(e){const{mergedClsPrefixRef:t,mergedRtlRef:o,mergedComponentPropsRef:c}=at(e),r=Rt("InternalSelectMenu",o,t),a=ze("InternalSelectMenu","-internal-select-menu",mn,Lo,e,re(e,"clsPrefix")),d=I(null),n=I(null),g=I(null),v=E(()=>e.treeMate.getFlattenedNodes()),m=E(()=>wo(v.value)),w=I(null);function B(){const{treeMate:s}=e;let O=null;const{value:ge}=e;ge===null?O=s.getFirstAvailableNode():(e.multiple?O=s.getNode((ge||[])[(ge||[]).length-1]):O=s.getNode(ge),(!O||O.disabled)&&(O=s.getFirstAvailableNode())),$(O||null)}function S(){const{value:s}=w;s&&!e.treeMate.getNode(s.key)&&(w.value=null)}let C;_e(()=>e.show,s=>{s?C=_e(()=>e.treeMate,()=>{e.resetMenuOnOptionsChange?(e.autoPending?B():S(),St(Y)):S()},{immediate:!0}):C?.()},{immediate:!0}),Lt(()=>{C?.()});const b=E(()=>wt(a.value.self[le("optionHeight",e.size)])),T=E(()=>Le(a.value.self[le("padding",e.size)])),k=E(()=>e.multiple&&Array.isArray(e.value)?new Set(e.value):new Set),y=E(()=>{const s=v.value;return s&&s.length===0}),M=E(()=>c?.value?.Select?.renderEmpty);function D(s){const{onToggle:O}=e;O&&O(s)}function H(s){const{onScroll:O}=e;O&&O(s)}function L(s){g.value?.sync(),H(s)}function Q(){g.value?.sync()}function te(){const{value:s}=w;return s||null}function ae(s,O){O.disabled||$(O,!1)}function se(s,O){O.disabled||D(O)}function oe(s){Ue(s,"action")||e.onKeyup?.(s)}function j(s){Ue(s,"action")||e.onKeydown?.(s)}function h(s){e.onMousedown?.(s),!e.focusable&&s.preventDefault()}function p(){const{value:s}=w;s&&$(s.getNext({loop:!0}),!0)}function A(){const{value:s}=w;s&&$(s.getPrev({loop:!0}),!0)}function $(s,O=!1){w.value=s,O&&Y()}function Y(){const s=w.value;if(!s)return;const O=m.value(s.key);O!==null&&(e.virtualScroll?n.value?.scrollTo({index:O}):g.value?.scrollTo({index:O,elSize:b.value}))}function G(s){d.value?.contains(s.target)&&e.onFocus?.(s)}function V(s){d.value?.contains(s.relatedTarget)||e.onBlur?.(s)}lt(xt,{handleOptionMouseEnter:ae,handleOptionClick:se,valueSetRef:k,pendingTmNodeRef:w,nodePropsRef:re(e,"nodeProps"),showCheckmarkRef:re(e,"showCheckmark"),multipleRef:re(e,"multiple"),valueRef:re(e,"value"),renderLabelRef:re(e,"renderLabel"),renderOptionRef:re(e,"renderOption"),labelFieldRef:re(e,"labelField"),valueFieldRef:re(e,"valueField")}),lt(xo,d),Ge(()=>{const{value:s}=g;s&&s.sync()});const ee=E(()=>{const{size:s}=e,{common:{cubicBezierEaseInOut:O},self:{height:ge,borderRadius:Se,color:xe,groupHeaderTextColor:be,actionDividerColor:de,optionTextColorPressed:Re,optionTextColor:Ce,optionTextColorDisabled:ye,optionTextColorActive:Ne,optionOpacityDisabled:De,optionCheckColor:Pe,actionTextColor:Ie,optionColorPending:He,optionColorActive:Ve,loadingColor:Ke,loadingSize:Ee,optionColorActivePending:Ae,[le("optionFontSize",s)]:Me,[le("optionHeight",s)]:i,[le("optionPadding",s)]:_}}=a.value;return{"--n-height":ge,"--n-action-divider-color":de,"--n-action-text-color":Ie,"--n-bezier":O,"--n-border-radius":Se,"--n-color":xe,"--n-option-font-size":Me,"--n-group-header-text-color":be,"--n-option-check-color":Pe,"--n-option-color-pending":He,"--n-option-color-active":Ve,"--n-option-color-active-pending":Ae,"--n-option-height":i,"--n-option-opacity-disabled":De,"--n-option-text-color":Ce,"--n-option-text-color-active":Ne,"--n-option-text-color-disabled":ye,"--n-option-text-color-pressed":Re,"--n-option-padding":_,"--n-option-padding-left":Le(_,"left"),"--n-option-padding-right":Le(_,"right"),"--n-loading-color":Ke,"--n-loading-size":Ee}}),{inlineThemeDisabled:q}=e,fe=q?st("internal-select-menu",E(()=>e.size[0]),ee,e):void 0,ce={selfRef:d,next:p,prev:A,getPendingTmNode:te};return jt(d,e.onResize),{mergedTheme:a,mergedClsPrefix:t,rtlEnabled:r,virtualListRef:n,scrollbarRef:g,itemSize:b,padding:T,flattenedNodes:v,empty:y,mergedRenderEmpty:M,virtualListContainer(){const{value:s}=n;return s?.listElRef},virtualListContent(){const{value:s}=n;return s?.itemsElRef},doScroll:H,handleFocusin:G,handleFocusout:V,handleKeyUp:oe,handleKeyDown:j,handleMouseDown:h,handleVirtualListResize:Q,handleVirtualListScroll:L,cssVars:q?void 0:ee,themeClass:fe?.themeClass,onRender:fe?.onRender,...ce}},render(){const{$slots:e,virtualScroll:t,clsPrefix:o,mergedTheme:c,themeClass:r,onRender:a}=this;return a?.(),u(),x("div",{ref:"selfRef",tabindex:this.focusable?0:-1,class:P([`${o}-base-select-menu`,`${o}-base-select-menu--${this.size}-size`,this.rtlEnabled&&`${o}-base-select-menu--rtl`,r,this.multiple&&`${o}-base-select-menu--multiple`]),style:qe(this.cssVars),onFocusin:this.handleFocusin,onFocusout:this.handleFocusout,onKeyup:this.handleKeyUp,onKeydown:this.handleKeyDown,onMousedown:this.handleMouseDown,onMouseenter:this.onMouseenter,onMouseleave:this.onMouseleave},[R(()=>rt(e.header,d=>d&&(u(),x("div",{class:P(`${o}-base-select-menu__header`),"data-header":!0,key:"header"},[R(()=>d)],2)))),this.loading?(u(),x("div",{key:0,class:P(`${o}-base-select-menu__loading`)},[(u(),Z(Eo,{clsPrefix:o,strokeWidth:20},null,8,["clsPrefix"]))],2)):(u(),x(ue,{key:1},[this.empty?(u(),x("div",{key:1,class:P(`${o}-base-select-menu__empty`),"data-empty":!0},[R(()=>Wo(e.empty,()=>[this.mergedRenderEmpty?.()||(u(),Z(yo,{theme:c.peers.Empty,themeOverrides:c.peerOverrides.Empty,size:this.size},null,8,["theme","themeOverrides","size"]))]))],2)):(u(),Z(Ao,Te({key:0,ref:"scrollbarRef",theme:c.peers.Scrollbar,themeOverrides:c.peerOverrides.Scrollbar,scrollable:this.scrollable,container:t?this.virtualListContainer:void 0,content:t?this.virtualListContent:void 0,onScroll:t?void 0:this.doScroll},this.scrollbarProps),{default:()=>t?(u(),Z(nn,{key:1,ref:"virtualListRef",class:P(`${o}-virtual-list`),items:this.flattenedNodes,itemSize:this.itemSize,showScrollbar:!1,paddingTop:this.padding.top,paddingBottom:this.padding.bottom,onResize:this.handleVirtualListResize,onScroll:this.handleVirtualListScroll,itemResizable:!0},{default:({item:d})=>d.isGroup?(u(),Z(_t,{key:d.key,clsPrefix:o,tmNode:d},null,8,["clsPrefix","tmNode"])):d.ignored?null:(u(),Z(Et,{clsPrefix:o,key:d.key,tmNode:d},null,8,["clsPrefix","tmNode"]))},1032,["class","items","itemSize","paddingTop","paddingBottom","onResize","onScroll"])):(u(),x("div",{key:4,class:P(`${o}-base-select-menu-option-wrapper`),style:qe({paddingTop:this.padding.top,paddingBottom:this.padding.bottom})},[R(()=>this.flattenedNodes.map(d=>d.isGroup?(u(),Z(_t,{key:d.key,clsPrefix:o,tmNode:d},null,8,["clsPrefix","tmNode"])):(u(),Z(Et,{clsPrefix:o,key:d.key,tmNode:d},null,8,["clsPrefix","tmNode"]))))],6))},1040,["theme","themeOverrides","scrollable","container","content","onScroll"]))],64)),R(()=>rt(e.action,d=>d&&[(u(),x("div",{class:P(`${o}-base-select-menu__action`),"data-action":!0,key:"action"},[R(()=>d)],2)),(u(),Z(vn,{onFocus:this.onTabOut,key:"focus-detector"},null,8,["onFocus"]))]))],46,Cn)}});function it(e){return e.type==="group"}function Ut(e){return e.type==="ignored"}function Ct(e,t){try{return!!(1+t.toString().toLowerCase().indexOf(e.trim().toLowerCase()))}catch{return!1}}function wn(e,t){return{getIsGroup:it,getIgnored:Ut,getKey(o){return it(o)?o.name||o.key||"key-required":o[e]},getChildren(o){return o[t]}}}function xn(e,t,o,c){if(!t)return e;function r(a){if(!Array.isArray(a))return[];const d=[];for(const n of a)if(it(n)){const g=r(n[c]);g.length&&d.push(Object.assign({},n,{[c]:g}))}else{if(Ut(n))continue;t(o,n)&&d.push(n)}return d}return r(e)}function kn(e,t,o){const c=new Map;return e.forEach(r=>{it(r)?r[o].forEach(a=>{c.set(a[t],a)}):c.set(r[t],r)}),c}var Sn=he([W("base-selection",`
 --n-padding-single: var(--n-padding-single-top) var(--n-padding-single-right) var(--n-padding-single-bottom) var(--n-padding-single-left);
 --n-padding-multiple: var(--n-padding-multiple-top) var(--n-padding-multiple-right) var(--n-padding-multiple-bottom) var(--n-padding-multiple-left);
 position: relative;
 z-index: auto;
 box-shadow: none;
 width: 100%;
 max-width: 100%;
 display: inline-block;
 vertical-align: bottom;
 border-radius: var(--n-border-radius);
 min-height: var(--n-height);
 line-height: 1.5;
 font-size: var(--n-font-size);
 `,[W("base-loading",`
 color: var(--n-loading-color);
 `),W("base-selection-tags","min-height: var(--n-height);"),N("border, state-border",`
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 pointer-events: none;
 border: var(--n-border);
 border-radius: inherit;
 transition:
 box-shadow .3s var(--n-bezier),
 border-color .3s var(--n-bezier);
 `),N("state-border",`
 z-index: 1;
 border-color: #0000;
 `),W("base-suffix",`
 cursor: pointer;
 position: absolute;
 top: 50%;
 transform: translateY(-50%);
 right: 10px;
 `,[N("arrow",`
 font-size: var(--n-arrow-size);
 color: var(--n-arrow-color);
 transition: color .3s var(--n-bezier);
 `)]),W("base-selection-overlay",`
 display: flex;
 align-items: center;
 white-space: nowrap;
 pointer-events: none;
 position: absolute;
 top: 0;
 right: 0;
 bottom: 0;
 left: 0;
 padding: var(--n-padding-single);
 transition: color .3s var(--n-bezier);
 `,[N("wrapper",`
 flex-basis: 0;
 flex-grow: 1;
 overflow: hidden;
 text-overflow: ellipsis;
 `)]),W("base-selection-placeholder",`
 color: var(--n-placeholder-color);
 `,[N("inner",`
 max-width: 100%;
 overflow: hidden;
 `)]),W("base-selection-tags",`
 cursor: pointer;
 outline: none;
 box-sizing: border-box;
 position: relative;
 z-index: auto;
 display: flex;
 padding: var(--n-padding-multiple);
 flex-wrap: wrap;
 align-items: center;
 width: 100%;
 vertical-align: bottom;
 background-color: var(--n-color);
 border-radius: inherit;
 transition:
 color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 `),W("base-selection-label",`
 height: var(--n-height);
 display: inline-flex;
 width: 100%;
 vertical-align: bottom;
 cursor: pointer;
 outline: none;
 z-index: auto;
 box-sizing: border-box;
 position: relative;
 transition:
 color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 border-radius: inherit;
 background-color: var(--n-color);
 align-items: center;
 `,[W("base-selection-input",`
 font-size: inherit;
 line-height: inherit;
 outline: none;
 cursor: pointer;
 box-sizing: border-box;
 border:none;
 width: 100%;
 padding: var(--n-padding-single);
 background-color: #0000;
 color: var(--n-text-color);
 transition: color .3s var(--n-bezier);
 caret-color: var(--n-caret-color);
 `,[N("content",`
 text-overflow: ellipsis;
 overflow: hidden;
 white-space: nowrap; 
 `)]),N("render-label",`
 color: var(--n-text-color);
 `)]),Be("disabled",[he("&:hover",[N("state-border",`
 box-shadow: var(--n-box-shadow-hover);
 border: var(--n-border-hover);
 `)]),ne("focus",[N("state-border",`
 box-shadow: var(--n-box-shadow-focus);
 border: var(--n-border-focus);
 `)]),ne("active",[N("state-border",`
 box-shadow: var(--n-box-shadow-active);
 border: var(--n-border-active);
 `),W("base-selection-label","background-color: var(--n-color-active);"),W("base-selection-tags","background-color: var(--n-color-active);")])]),ne("disabled","cursor: not-allowed;",[N("arrow",`
 color: var(--n-arrow-color-disabled);
 `),W("base-selection-label",`
 cursor: not-allowed;
 background-color: var(--n-color-disabled);
 `,[W("base-selection-input",`
 cursor: not-allowed;
 color: var(--n-text-color-disabled);
 `),N("render-label",`
 color: var(--n-text-color-disabled);
 `)]),W("base-selection-tags",`
 cursor: not-allowed;
 background-color: var(--n-color-disabled);
 `),W("base-selection-placeholder",`
 cursor: not-allowed;
 color: var(--n-placeholder-color-disabled);
 `)]),W("base-selection-input-tag",`
 height: calc(var(--n-height) - 6px);
 line-height: calc(var(--n-height) - 6px);
 outline: none;
 display: none;
 position: relative;
 margin-bottom: 3px;
 max-width: 100%;
 vertical-align: bottom;
 `,[N("input",`
 font-size: inherit;
 font-family: inherit;
 min-width: 1px;
 padding: 0;
 background-color: #0000;
 outline: none;
 border: none;
 max-width: 100%;
 overflow: hidden;
 width: 1em;
 line-height: inherit;
 cursor: pointer;
 color: var(--n-text-color);
 caret-color: var(--n-caret-color);
 `),N("mirror",`
 position: absolute;
 left: 0;
 top: 0;
 white-space: pre;
 visibility: hidden;
 user-select: none;
 -webkit-user-select: none;
 opacity: 0;
 `)]),["warning","error"].map(e=>ne(`${e}-status`,[N("state-border",`border: var(--n-border-${e});`),Be("disabled",[he("&:hover",[N("state-border",`
 box-shadow: var(--n-box-shadow-hover-${e});
 border: var(--n-border-hover-${e});
 `)]),ne("active",[N("state-border",`
 box-shadow: var(--n-box-shadow-active-${e});
 border: var(--n-border-active-${e});
 `),W("base-selection-label",`background-color: var(--n-color-active-${e});`),W("base-selection-tags",`background-color: var(--n-color-active-${e});`)]),ne("focus",[N("state-border",`
 box-shadow: var(--n-box-shadow-focus-${e});
 border: var(--n-border-focus-${e});
 `)])])]))]),W("base-selection-popover",`
 margin-bottom: -3px;
 display: flex;
 flex-wrap: wrap;
 margin-right: -8px;
 `),W("base-selection-tag-wrapper",`
 max-width: 100%;
 display: inline-flex;
 padding: 0 7px 3px 0;
 `,[he("&:last-child","padding-right: 0;"),W("tag",`
 font-size: 14px;
 max-width: 100%;
 `,[N("content",`
 line-height: 1.25;
 text-overflow: ellipsis;
 overflow: hidden;
 `)])])]);const Rn=["disabled","value","autofocus","onBlur","onFocus","onKeydown","onInput","onCompositionstart","onCompositionend"],Fn=["tabindex"],Tn=["title"],zn=["value","readonly","disabled","autofocus","onFocus","onBlur","onInput","onCompositionstart","onCompositionend"],Pn=["tabindex"],In=["onClick","onMouseenter","onMouseleave","onKeydown","onFocusin","onFocusout","onMousedown"];var Mn=me({name:"InternalSelection",props:{...ze.props,clsPrefix:{type:String,required:!0},bordered:{type:Boolean,default:void 0},active:Boolean,pattern:{type:String,default:""},placeholder:String,selectedOption:{type:Object,default:null},selectedOptions:{type:Array,default:null},labelField:{type:String,default:"label"},valueField:{type:String,default:"value"},multiple:Boolean,filterable:Boolean,clearable:Boolean,disabled:Boolean,size:{type:String,default:"medium"},loading:Boolean,autofocus:Boolean,showArrow:{type:Boolean,default:!0},inputProps:Object,focused:Boolean,renderTag:Function,onKeydown:Function,onClick:Function,onBlur:Function,onFocus:Function,onDeleteOption:Function,maxTagCount:[String,Number],ellipsisTagPopoverProps:Object,onClear:Function,onPatternInput:Function,onPatternFocus:Function,onPatternBlur:Function,renderLabel:Function,status:String,inlineThemeDisabled:Boolean,ignoreComposition:{type:Boolean,default:!0},onResize:Function},setup(e){const{mergedClsPrefixRef:t,mergedRtlRef:o}=at(e),c=Rt("InternalSelection",o,t),r=I(null),a=I(null),d=I(null),n=I(null),g=I(null),v=I(null),m=I(null),w=I(null),B=I(null),S=I(null),C=I(!1),b=I(!1),T=I(!1),k=ze("InternalSelection","-internal-selection",Sn,Do,e,re(e,"clsPrefix")),y=E(()=>e.clearable&&!e.disabled&&(T.value||e.active)),M=E(()=>e.selectedOption?e.renderTag?e.renderTag({option:e.selectedOption,handleClose:()=>{}}):e.renderLabel?e.renderLabel(e.selectedOption,!0):We(e.selectedOption[e.labelField],e.selectedOption,!0):e.placeholder),D=E(()=>{const i=e.selectedOption;if(i)return i[e.labelField]}),H=E(()=>e.multiple?!!(Array.isArray(e.selectedOptions)&&e.selectedOptions.length):e.selectedOption!==null);function L(){const{value:i}=r;if(i){const{value:_}=a;_&&(_.style.width=`${i.offsetWidth}px`,e.maxTagCount!=="responsive"&&B.value?.sync({showAllItemsBeforeCalculate:!1}))}}function Q(){const{value:i}=S;i&&(i.style.display="none")}function te(){const{value:i}=S;i&&(i.style.display="inline-block")}_e(re(e,"active"),i=>{i||Q()}),_e(re(e,"pattern"),()=>{e.multiple&&St(L)});function ae(i){const{onFocus:_}=e;_&&_(i)}function se(i){const{onBlur:_}=e;_&&_(i)}function oe(i){const{onDeleteOption:_}=e;_&&_(i)}function j(i){const{onClear:_}=e;_&&_(i)}function h(i){const{onPatternInput:_}=e;_&&_(i)}function p(i){(!i.relatedTarget||!d.value?.contains(i.relatedTarget))&&ae(i)}function A(i){d.value?.contains(i.relatedTarget)||se(i)}function $(i){j(i)}function Y(){T.value=!0}function G(){T.value=!1}function V(i){!e.active||!e.filterable||i.target!==a.value&&i.preventDefault()}function ee(i){oe(i)}const q=I(!1);function fe(i){if(i.key==="Backspace"&&!q.value&&!e.pattern.length){const{selectedOptions:_}=e;_?.length&&ee(_[_.length-1])}}let ce=null;function s(i){const{value:_}=r;_&&(_.textContent=i.target.value,L()),e.ignoreComposition&&q.value?ce=i:h(i)}function O(){q.value=!0}function ge(){q.value=!1,e.ignoreComposition&&h(ce),ce=null}function Se(i){b.value=!0,e.onPatternFocus?.(i)}function xe(i){b.value=!1,e.onPatternBlur?.(i)}function be(){if(e.filterable)b.value=!1,v.value?.blur(),a.value?.blur();else if(e.multiple){const{value:i}=n;i?.blur()}else{const{value:i}=g;i?.blur()}}function de(){e.filterable?(b.value=!1,v.value?.focus()):e.multiple?n.value?.focus():g.value?.focus()}function Re(){const{value:i}=a;i&&(te(),i.focus())}function Ce(){const{value:i}=a;i&&i.blur()}function ye(i){const{value:_}=m;_&&_.setTextContent(`+${i}`)}function Ne(){const{value:i}=w;return i}function De(){return a.value}let Pe=null;function Ie(){Pe!==null&&window.clearTimeout(Pe)}function He(){e.active||(Ie(),Pe=window.setTimeout(()=>{H.value&&(C.value=!0)},100))}function Ve(){Ie()}function Ke(i){i||(Ie(),C.value=!1)}_e(H,i=>{i||(C.value=!1)}),Ge(()=>{Ho(()=>{const i=v.value;i&&(e.disabled?i.removeAttribute("tabindex"):i.tabIndex=b.value?-1:0)})}),jt(d,e.onResize);const{inlineThemeDisabled:Ee}=e,Ae=E(()=>{const{size:i}=e,{common:{cubicBezierEaseInOut:_},self:{fontWeight:ct,borderRadius:dt,color:ut,placeholderColor:ht,textColor:Xe,paddingSingle:Ye,paddingMultiple:Je,caretColor:ft,colorDisabled:vt,textColorDisabled:Ze,placeholderColorDisabled:Qe,colorActive:l,boxShadowFocus:f,boxShadowActive:F,boxShadowHover:z,border:K,borderFocus:U,borderHover:X,borderActive:ie,arrowColor:Oe,arrowColorDisabled:qt,loadingColor:Gt,colorActiveWarning:Xt,boxShadowFocusWarning:Yt,boxShadowActiveWarning:Jt,boxShadowHoverWarning:Zt,borderWarning:Qt,borderFocusWarning:eo,borderHoverWarning:to,borderActiveWarning:oo,colorActiveError:no,boxShadowFocusError:lo,boxShadowActiveError:ro,boxShadowHoverError:io,borderError:ao,borderFocusError:so,borderHoverError:co,borderActiveError:uo,clearColor:ho,clearColorHover:fo,clearColorPressed:vo,clearSize:go,arrowSize:bo,[le("height",i)]:po,[le("fontSize",i)]:mo}}=k.value,et=Le(Ye),tt=Le(Je);return{"--n-bezier":_,"--n-border":K,"--n-border-active":ie,"--n-border-focus":U,"--n-border-hover":X,"--n-border-radius":dt,"--n-box-shadow-active":F,"--n-box-shadow-focus":f,"--n-box-shadow-hover":z,"--n-caret-color":ft,"--n-color":ut,"--n-color-active":l,"--n-color-disabled":vt,"--n-font-size":mo,"--n-height":po,"--n-padding-single-top":et.top,"--n-padding-multiple-top":tt.top,"--n-padding-single-right":et.right,"--n-padding-multiple-right":tt.right,"--n-padding-single-left":et.left,"--n-padding-multiple-left":tt.left,"--n-padding-single-bottom":et.bottom,"--n-padding-multiple-bottom":tt.bottom,"--n-placeholder-color":ht,"--n-placeholder-color-disabled":Qe,"--n-text-color":Xe,"--n-text-color-disabled":Ze,"--n-arrow-color":Oe,"--n-arrow-color-disabled":qt,"--n-loading-color":Gt,"--n-color-active-warning":Xt,"--n-box-shadow-focus-warning":Yt,"--n-box-shadow-active-warning":Jt,"--n-box-shadow-hover-warning":Zt,"--n-border-warning":Qt,"--n-border-focus-warning":eo,"--n-border-hover-warning":to,"--n-border-active-warning":oo,"--n-color-active-error":no,"--n-box-shadow-focus-error":lo,"--n-box-shadow-active-error":ro,"--n-box-shadow-hover-error":io,"--n-border-error":ao,"--n-border-focus-error":so,"--n-border-hover-error":co,"--n-border-active-error":uo,"--n-clear-size":go,"--n-clear-color":ho,"--n-clear-color-hover":fo,"--n-clear-color-pressed":vo,"--n-arrow-size":bo,"--n-font-weight":ct}}),Me=Ee?st("internal-selection",E(()=>e.size[0]),Ae,e):void 0;return{mergedTheme:k,mergedClearable:y,mergedClsPrefix:t,rtlEnabled:c,patternInputFocused:b,filterablePlaceholder:M,label:D,selected:H,showTagsPanel:C,isComposing:q,counterRef:m,counterWrapperRef:w,patternInputMirrorRef:r,patternInputRef:a,selfRef:d,multipleElRef:n,singleElRef:g,patternInputWrapperRef:v,overflowRef:B,inputTagElRef:S,handleMouseDown:V,handleFocusin:p,handleClear:$,handleMouseEnter:Y,handleMouseLeave:G,handleDeleteOption:ee,handlePatternKeyDown:fe,handlePatternInputInput:s,handlePatternInputBlur:xe,handlePatternInputFocus:Se,handleMouseEnterCounter:He,handleMouseLeaveCounter:Ve,handleFocusout:A,handleCompositionEnd:ge,handleCompositionStart:O,onPopoverUpdateShow:Ke,focus:de,focusInput:Re,blur:be,blurInput:Ce,updateCounter:ye,getCounter:Ne,getTail:De,renderLabel:e.renderLabel,cssVars:Ee?void 0:Ae,themeClass:Me?.themeClass,onRender:Me?.onRender}},render(){const{status:e,multiple:t,size:o,disabled:c,filterable:r,maxTagCount:a,bordered:d,clsPrefix:n,ellipsisTagPopoverProps:g,onRender:v,renderTag:m,renderLabel:w}=this;v?.();const B=a==="responsive",S=typeof a=="number",C=B||S,b=(u(),Z(No,null,{default:()=>(u(),Z(Jo,{clsPrefix:n,loading:this.loading,showArrow:this.showArrow,showClear:this.mergedClearable&&this.selected,onClear:this.handleClear},{default:()=>this.$slots.arrow?.()},1032,["clsPrefix","loading","showArrow","showClear","onClear"]))},1024));let T;if(t){const{labelField:k}=this,y=j=>(u(),x("div",{class:P(`${n}-base-selection-tag-wrapper`),key:j.value},[m?(u(),x(ue,{key:0},[R(()=>m({option:j,handleClose:()=>{this.handleDeleteOption(j)}}))],64)):(u(),Z(mt,{key:1,size:o,closable:!j.disabled,disabled:c,onClose:()=>{this.handleDeleteOption(j)},internalCloseIsButtonTag:!1,internalCloseFocusable:!1},{default:()=>w?w(j,!0):We(j[k],j,!0)},1032,["size","closable","disabled","onClose"]))],2)),M=()=>(S?this.selectedOptions.slice(0,a):this.selectedOptions).map(y),D=r?(u(),x("div",{class:P(`${n}-base-selection-input-tag`),ref:"inputTagElRef",key:"__input-tag__"},[ve("input",Te(this.inputProps,{ref:"patternInputRef",tabindex:-1,disabled:c,value:this.pattern,autofocus:this.autofocus,class:`${n}-base-selection-input-tag__input`,onBlur:this.handlePatternInputBlur,onFocus:this.handlePatternInputFocus,onKeydown:this.handlePatternKeyDown,onInput:this.handlePatternInputInput,onCompositionstart:this.handleCompositionStart,onCompositionend:this.handleCompositionEnd}),null,16,Rn),ve("span",{ref:"patternInputMirrorRef",class:P(`${n}-base-selection-input-tag__mirror`)},[R(()=>this.pattern)],2)],2)):null,H=B?()=>(u(),x("div",{class:P(`${n}-base-selection-tag-wrapper`),ref:"counterWrapperRef"},[(u(),Z(mt,{size:o,ref:"counterRef",onMouseenter:this.handleMouseEnterCounter,onMouseleave:this.handleMouseLeaveCounter,disabled:c},null,8,["size","onMouseenter","onMouseleave","disabled"]))],2)):void 0;let L;if(S){const j=this.selectedOptions.length-a;j>0&&(L=(h=>(u(),x("div",{class:P(`${n}-base-selection-tag-wrapper`),key:"__counter__"},[(u(),Z(mt,{size:o,ref:"counterRef",onMouseenter:this.handleMouseEnterCounter,disabled:c},{default:()=>`+${j}`},1032,["size","onMouseenter","disabled"]))],2)))())}const Q=B?r?(u(),Z($t,{key:3,ref:"overflowRef",updateCounter:this.updateCounter,getCounter:this.getCounter,getTail:this.getTail,style:{width:"100%",display:"flex",overflow:"hidden"}},{default:M,counter:H,tail:()=>D},1032,["updateCounter","getCounter","getTail"])):(u(),Z($t,{key:4,ref:"overflowRef",updateCounter:this.updateCounter,getCounter:this.getCounter,style:{width:"100%",display:"flex",overflow:"hidden"}},{default:M,counter:H},1032,["updateCounter","getCounter"])):S&&L?M().concat(L):M(),te=C?()=>(u(),x("div",{class:P(`${n}-base-selection-popover`)},[B?(u(),x(ue,{key:0},[R(()=>M())],64)):(u(),x(ue,{key:1},[R(()=>this.selectedOptions.map(y))],64))],2)):void 0,ae=C?{show:this.showTagsPanel,trigger:"hover",overlap:!0,placement:"top",width:"trigger",onUpdateShow:this.onPopoverUpdateShow,theme:this.mergedTheme.peers.Popover,themeOverrides:this.mergedTheme.peerOverrides.Popover,...g}:null,se=!this.selected&&(!this.active||!this.pattern&&!this.isComposing)?(u(),x("div",{key:5,class:P(`${n}-base-selection-placeholder ${n}-base-selection-overlay`)},[ve("div",{class:P(`${n}-base-selection-placeholder__inner`)},[R(()=>this.placeholder)],2)],2)):null,oe=r?(u(),x("div",{key:6,ref:"patternInputWrapperRef",class:P(`${n}-base-selection-tags`)},[R(()=>Q),B?R(()=>null):(u(),x(ue,{key:1},[R(()=>D)],64)),R(()=>b)],2)):(u(),x("div",{key:7,ref:"multipleElRef",class:P(`${n}-base-selection-tags`),tabindex:c?void 0:0},[R(()=>Q),R(()=>b)],10,Fn));T=(j=>(u(),x(ue,{key:8},[C?(u(),Z(ko,Te({key:0},ae,{scrollable:!0,style:"max-height: calc(var(--v-target-height) * 6.6);"}),{trigger:()=>oe,default:te},1040)):(u(),x(ue,{key:1},[R(()=>oe)],64)),R(()=>se)],64)))()}else if(r){const k=this.pattern||this.isComposing,y=this.active?!k:!this.selected,M=this.active?!1:this.selected;T=(D=>(u(),x("div",{key:9,ref:"patternInputWrapperRef",class:P(`${n}-base-selection-label`),title:this.patternInputFocused?void 0:Ft(this.label)},[ve("input",Te(this.inputProps,{ref:"patternInputRef",class:`${n}-base-selection-input`,value:this.active?this.pattern:"",placeholder:"",readonly:c,disabled:c,tabindex:-1,autofocus:this.autofocus,onFocus:this.handlePatternInputFocus,onBlur:this.handlePatternInputBlur,onInput:this.handlePatternInputInput,onCompositionstart:this.handleCompositionStart,onCompositionend:this.handleCompositionEnd}),null,16,zn),M?(u(),x("div",{class:P(`${n}-base-selection-label__render-label ${n}-base-selection-overlay`),key:"input"},[ve("div",{class:P(`${n}-base-selection-overlay__wrapper`)},[m?(u(),x(ue,{key:0},[R(()=>m({option:this.selectedOption,handleClose:()=>{}}))],64)):(u(),x(ue,{key:1},[w?(u(),x(ue,{key:0},[R(()=>w(this.selectedOption,!0))],64)):(u(),x(ue,{key:1},[R(()=>We(this.label,this.selectedOption,!0))],64))],64))],2)],2)):R(()=>null),y?(u(),x("div",{class:P(`${n}-base-selection-placeholder ${n}-base-selection-overlay`),key:"placeholder"},[ve("div",{class:P(`${n}-base-selection-overlay__wrapper`)},[R(()=>this.filterablePlaceholder)],2)],2)):R(()=>null),R(()=>b)],10,Tn)))()}else T=(k=>(u(),x("div",{key:10,ref:"singleElRef",class:P(`${n}-base-selection-label`),tabindex:this.disabled?void 0:0},[this.label!==void 0?(u(),x("div",{class:P(`${n}-base-selection-input`),title:Ft(this.label),key:"input"},[ve("div",{class:P(`${n}-base-selection-input__content`)},[m?(u(),x(ue,{key:0},[R(()=>m({option:this.selectedOption,handleClose:()=>{}}))],64)):(u(),x(ue,{key:1},[w?(u(),x(ue,{key:0},[R(()=>w(this.selectedOption,!0))],64)):(u(),x(ue,{key:1},[R(()=>We(this.label,this.selectedOption,!0))],64))],64))],2)],10,["title"])):(u(),x("div",{class:P(`${n}-base-selection-placeholder ${n}-base-selection-overlay`),key:"placeholder"},[ve("div",{class:P(`${n}-base-selection-placeholder__inner`)},[R(()=>this.placeholder)],2)],2)),R(()=>b)],10,Pn)))();return u(),x("div",{ref:"selfRef",class:P([`${n}-base-selection`,this.rtlEnabled&&`${n}-base-selection--rtl`,this.themeClass,e&&`${n}-base-selection--${e}-status`,{[`${n}-base-selection--active`]:this.active,[`${n}-base-selection--selected`]:this.selected||this.active&&this.pattern,[`${n}-base-selection--disabled`]:this.disabled,[`${n}-base-selection--multiple`]:this.multiple,[`${n}-base-selection--focus`]:this.focused}]),style:qe(this.cssVars),onClick:this.onClick,onMouseenter:this.handleMouseEnter,onMouseleave:this.handleMouseLeave,onKeydown:this.onKeydown,onFocusin:this.handleFocusin,onFocusout:this.handleFocusout,onMousedown:this.handleMouseDown},[R(()=>T),d?(u(),x("div",{key:0,class:P(`${n}-base-selection__border`)},null,2)):R(()=>null),d?(u(),x("div",{key:2,class:P(`${n}-base-selection__state-border`)},null,2)):R(()=>null)],46,In)}}),On=he([W("select",`
 z-index: auto;
 outline: none;
 width: 100%;
 position: relative;
 font-weight: var(--n-font-weight);
 `),W("select-menu",`
 margin: 4px 0;
 box-shadow: var(--n-menu-box-shadow);
 `,[Ht({originalTransition:"background-color .3s var(--n-bezier), box-shadow .3s var(--n-bezier)"})])]);const Bn={...ze.props,to:yt.propTo,bordered:{type:Boolean,default:void 0},clearable:Boolean,clearCreatedOptionsOnClear:{type:Boolean,default:!0},clearFilterAfterSelect:{type:Boolean,default:!0},options:{type:Array,default:()=>[]},defaultValue:{type:[String,Number,Array],default:null},keyboard:{type:Boolean,default:!0},value:[String,Number,Array],placeholder:String,menuProps:Object,multiple:Boolean,size:String,menuSize:{type:String},filterable:Boolean,disabled:{type:Boolean,default:void 0},remote:Boolean,loading:Boolean,filter:Function,placement:{type:String,default:"bottom-start"},widthMode:{type:String,default:"trigger"},tag:Boolean,onCreate:Function,fallbackOption:{type:[Function,Boolean],default:void 0},show:{type:Boolean,default:void 0},showArrow:{type:Boolean,default:!0},maxTagCount:[Number,String],ellipsisTagPopoverProps:Object,consistentMenuWidth:{type:Boolean,default:!0},virtualScroll:{type:Boolean,default:!0},labelField:{type:String,default:"label"},valueField:{type:String,default:"value"},childrenField:{type:String,default:"children"},renderLabel:Function,renderOption:Function,renderTag:Function,"onUpdate:value":[Function,Array],inputProps:Object,nodeProps:Function,ignoreComposition:{type:Boolean,default:!0},showOnFocus:Boolean,onUpdateValue:[Function,Array],onBlur:[Function,Array],onClear:[Function,Array],onFocus:[Function,Array],onScroll:[Function,Array],onSearch:[Function,Array],onUpdateShow:[Function,Array],"onUpdate:show":[Function,Array],displayDirective:{type:String,default:"show"},resetMenuOnOptionsChange:{type:Boolean,default:!0},status:String,showCheckmark:{type:Boolean,default:!0},scrollbarProps:Object,onChange:[Function,Array],items:Array};var Ln=me({name:"Select",props:Bn,slots:Object,setup(e){const{mergedClsPrefixRef:t,mergedBorderedRef:o,namespaceRef:c,inlineThemeDisabled:r,mergedComponentPropsRef:a}=at(e),d=ze("Select","-select",On,Yo,e,t),n=I(e.defaultValue),g=re(e,"value"),v=It(g,n),m=I(!1),w=I(""),B=Qo(e,["items","options"]),S=I([]),C=I([]),b=E(()=>C.value.concat(S.value).concat(B.value)),T=E(()=>{const{filter:l}=e;if(l)return l;const{labelField:f,valueField:F}=e;return(z,K)=>{if(!K)return!1;const U=K[f];if(typeof U=="string")return Ct(z,U);const X=K[F];return typeof X=="string"?Ct(z,X):typeof X=="number"?Ct(z,String(X)):!1}}),k=E(()=>{if(e.remote)return B.value;{const{value:l}=b,{value:f}=w;return!f.length||!e.filterable?l:xn(l,T.value,f,e.childrenField)}}),y=E(()=>{const{valueField:l,childrenField:f}=e,F=wn(l,f);return To(k.value,F)}),M=E(()=>kn(b.value,e.valueField,e.childrenField)),D=I(!1),H=It(re(e,"show"),D),L=I(null),Q=I(null),te=I(null),{localeRef:ae}=Zo("Select"),se=E(()=>e.placeholder??ae.value.placeholder),oe=[],j=I(new Map),h=E(()=>{const{fallbackOption:l}=e;if(l===void 0){const{labelField:f,valueField:F}=e;return z=>({[f]:String(z),[F]:z})}return l===!1?!1:f=>Object.assign(l(f),{value:f})});function p(l){const f=e.remote,{value:F}=j,{value:z}=M,{value:K}=h,U=[];return l.forEach(X=>{if(z.has(X))U.push(z.get(X));else if(f&&F.has(X))U.push(F.get(X));else if(K){const ie=K(X);ie&&U.push(ie)}}),U}const A=E(()=>{if(e.multiple){const{value:l}=v;return Array.isArray(l)?p(l):[]}return null}),$=E(()=>{const{value:l}=v;return!e.multiple&&!Array.isArray(l)?l===null?null:p([l])[0]||null:null}),Y=Ko(e,{mergedSize:l=>{const{size:f}=e;if(f)return f;const{mergedSize:F}=l||{};if(F?.value)return F.value;const z=a?.value?.Select?.size;return z||"medium"}}),{mergedSizeRef:G,mergedDisabledRef:V,mergedStatusRef:ee}=Y;function q(l,f){const{onChange:F,"onUpdate:value":z,onUpdateValue:K}=e,{nTriggerFormChange:U,nTriggerFormInput:X}=Y;F&&pe(F,l,f),K&&pe(K,l,f),z&&pe(z,l,f),n.value=l,U(),X()}function fe(l){const{onBlur:f}=e,{nTriggerFormBlur:F}=Y;f&&pe(f,l),F()}function ce(){const{onClear:l}=e;l&&pe(l)}function s(l){const{onFocus:f,showOnFocus:F}=e,{nTriggerFormFocus:z}=Y;f&&pe(f,l),z(),F&&be()}function O(l){const{onSearch:f}=e;f&&pe(f,l)}function ge(l){const{onScroll:f}=e;f&&pe(f,l)}function Se(){const{remote:l,multiple:f}=e;if(l){const{value:F}=j;if(f){const{valueField:z}=e;A.value?.forEach(K=>{F.set(K[z],K)})}else{const z=$.value;z&&F.set(z[e.valueField],z)}}}function xe(l){const{onUpdateShow:f,"onUpdate:show":F}=e;f&&pe(f,l),F&&pe(F,l),D.value=l}function be(){V.value||(xe(!0),D.value=!0,e.filterable&&Je())}function de(){xe(!1)}function Re(){w.value="",C.value=oe}const Ce=I(!1);function ye(){e.filterable&&(Ce.value=!0)}function Ne(){e.filterable&&(Ce.value=!1,H.value||Re())}function De(){V.value||(H.value?e.filterable?Je():de():be())}function Pe(l){te.value?.selfRef?.contains(l.relatedTarget)||(m.value=!1,fe(l),de())}function Ie(l){s(l),m.value=!0}function He(){m.value=!0}function Ve(l){L.value?.$el.contains(l.relatedTarget)||(m.value=!1,fe(l),de())}function Ke(){L.value?.focus(),de()}function Ee(l){H.value&&(L.value?.$el.contains(Uo(l))||de())}function Ae(l){if(!Array.isArray(l))return[];if(h.value)return Array.from(l);{const{remote:f}=e,{value:F}=M;if(f){const{value:z}=j;return l.filter(K=>F.has(K)||z.has(K))}else return l.filter(z=>F.has(z))}}function Me(l){i(l.rawNode)}function i(l){if(V.value)return;const{tag:f,remote:F,clearFilterAfterSelect:z,valueField:K}=e;if(f&&!F){const{value:U}=C,X=U[0]||null;if(X){const ie=S.value;ie.length?ie.push(X):S.value=[X],C.value=oe}}if(F&&j.value.set(l[K],l),e.multiple){const U=Ae(v.value),X=U.findIndex(ie=>ie===l[K]);if(~X){if(U.splice(X,1),f&&!F){const ie=_(l[K]);~ie&&(S.value.splice(ie,1),z&&(w.value=""))}}else U.push(l[K]),z&&(w.value="");q(U,p(U))}else{if(f&&!F){const U=_(l[K]);~U?S.value=[S.value[U]]:S.value=oe}Ye(),de(),q(l[K],l)}}function _(l){return S.value.findIndex(f=>f[e.valueField]===l)}function ct(l){H.value||be();const{value:f}=l.target;w.value=f;const{tag:F,remote:z}=e;if(O(f),F&&!z){if(!f){C.value=oe;return}const{onCreate:K}=e,U=K?K(f):{[e.labelField]:f,[e.valueField]:f},{valueField:X,labelField:ie}=e;B.value.some(Oe=>Oe[X]===U[X]||Oe[ie]===U[ie])||S.value.some(Oe=>Oe[X]===U[X]||Oe[ie]===U[ie])?C.value=oe:C.value=[U]}}function dt(l){l.stopPropagation();const{multiple:f,tag:F,remote:z,clearCreatedOptionsOnClear:K}=e;!f&&e.filterable&&de(),F&&!z&&K&&(S.value=oe),ce(),f?q([],[]):q(null,null)}function ut(l){!Ue(l,"action")&&!Ue(l,"empty")&&!Ue(l,"header")&&l.preventDefault()}function ht(l){ge(l)}function Xe(l){if(!e.keyboard){l.preventDefault();return}switch(l.key){case" ":if(e.filterable)break;l.preventDefault();case"Enter":if(!L.value?.isComposing){if(H.value){const f=te.value?.getPendingTmNode();f?Me(f):e.filterable||(de(),Ye())}else if(be(),e.tag&&Ce.value){const f=C.value[0];if(f){const F=f[e.valueField],{value:z}=v;e.multiple&&Array.isArray(z)&&z.includes(F)||i(f)}}}l.preventDefault();break;case"ArrowUp":if(l.preventDefault(),e.loading)return;H.value&&te.value?.prev();break;case"ArrowDown":if(l.preventDefault(),e.loading)return;H.value?te.value?.next():be();break;case"Escape":H.value&&(qo(l),de()),L.value?.focus()}}function Ye(){L.value?.focus()}function Je(){L.value?.focusInput()}function ft(){H.value&&Q.value?.syncPosition()}Se(),_e(re(e,"options"),Se);const vt={focus:()=>{L.value?.focus()},focusInput:()=>{L.value?.focusInput()},blur:()=>{L.value?.blur()},blurInput:()=>{L.value?.blurInput()}},Ze=E(()=>{const{self:{menuBoxShadow:l}}=d.value;return{"--n-menu-box-shadow":l}}),Qe=r?st("select",void 0,Ze,e):void 0;return{...vt,mergedStatus:ee,mergedClsPrefix:t,mergedBordered:o,namespace:c,treeMate:y,isMounted:jo(),triggerRef:L,menuRef:te,pattern:w,uncontrolledShow:D,mergedShow:H,adjustedTo:yt(e),uncontrolledValue:n,mergedValue:v,followerRef:Q,localizedPlaceholder:se,selectedOption:$,selectedOptions:A,mergedSize:G,mergedDisabled:V,focused:m,activeWithoutMenuOpen:Ce,inlineThemeDisabled:r,onTriggerInputFocus:ye,onTriggerInputBlur:Ne,handleTriggerOrMenuResize:ft,handleMenuFocus:He,handleMenuBlur:Ve,handleMenuTabOut:Ke,handleTriggerClick:De,handleToggle:Me,handleDeleteOption:i,handlePatternInput:ct,handleClear:dt,handleTriggerBlur:Pe,handleTriggerFocus:Ie,handleKeydown:Xe,handleMenuAfterLeave:Re,handleMenuClickOutside:Ee,handleMenuScroll:ht,handleMenuKeydown:Xe,handleMenuMousedown:ut,mergedTheme:d,cssVars:r?void 0:Ze,themeClass:Qe?.themeClass,onRender:Qe?.onRender}},render(){return u(),x("div",{class:P(`${this.mergedClsPrefix}-select`)},[Vo(So,null,{_:1,default:Fe(()=>[(u(),Z(Ro,null,{_:1,default:Fe(()=>(u(),Z(Mn,{ref:"triggerRef",inlineThemeDisabled:this.inlineThemeDisabled,status:this.mergedStatus,inputProps:this.inputProps,clsPrefix:this.mergedClsPrefix,showArrow:this.showArrow,maxTagCount:this.maxTagCount,ellipsisTagPopoverProps:this.ellipsisTagPopoverProps,bordered:this.mergedBordered,active:this.activeWithoutMenuOpen||this.mergedShow,pattern:this.pattern,placeholder:this.localizedPlaceholder,selectedOption:this.selectedOption,selectedOptions:this.selectedOptions,multiple:this.multiple,renderTag:this.renderTag,renderLabel:this.renderLabel,filterable:this.filterable,clearable:this.clearable,disabled:this.mergedDisabled,size:this.mergedSize,theme:this.mergedTheme.peers.InternalSelection,labelField:this.labelField,valueField:this.valueField,themeOverrides:this.mergedTheme.peerOverrides.InternalSelection,loading:this.loading,focused:this.focused,onClick:this.handleTriggerClick,onDeleteOption:this.handleDeleteOption,onPatternInput:this.handlePatternInput,onClear:this.handleClear,onBlur:this.handleTriggerBlur,onFocus:this.handleTriggerFocus,onKeydown:this.handleKeydown,onPatternBlur:this.onTriggerInputBlur,onPatternFocus:this.onTriggerInputFocus,onResize:this.handleTriggerOrMenuResize,ignoreComposition:this.ignoreComposition},{_:1,arrow:Fe(()=>[this.$slots.arrow?.()])},8,["inlineThemeDisabled","status","inputProps","clsPrefix","showArrow","maxTagCount","ellipsisTagPopoverProps","bordered","active","pattern","placeholder","selectedOption","selectedOptions","multiple","renderTag","renderLabel","filterable","clearable","disabled","size","theme","labelField","valueField","themeOverrides","loading","focused","onClick","onDeleteOption","onPatternInput","onClear","onBlur","onFocus","onKeydown","onPatternBlur","onPatternFocus","onResize","ignoreComposition"])))})),(u(),Z(Fo,{ref:"followerRef",show:this.mergedShow,to:this.adjustedTo,teleportDisabled:this.adjustedTo===yt.tdkey,containerClass:this.namespace,width:this.consistentMenuWidth?"target":void 0,minWidth:"target",placement:this.placement},{_:1,default:Fe(()=>(u(),Z(Dt,{name:"fade-in-scale-up-transition",appear:this.isMounted,onAfterLeave:this.handleMenuAfterLeave},{_:1,default:Fe(()=>this.mergedShow||this.displayDirective==="show"?(this.onRender?.(),Go((u(),Z(yn,Te(this.menuProps,{ref:"menuRef",onResize:this.handleTriggerOrMenuResize,inlineThemeDisabled:this.inlineThemeDisabled,virtualScroll:this.consistentMenuWidth&&this.virtualScroll,class:[`${this.mergedClsPrefix}-select-menu`,this.themeClass,this.menuProps?.class],clsPrefix:this.mergedClsPrefix,focusable:!0,labelField:this.labelField,valueField:this.valueField,autoPending:!0,nodeProps:this.nodeProps,theme:this.mergedTheme.peers.InternalSelectMenu,themeOverrides:this.mergedTheme.peerOverrides.InternalSelectMenu,treeMate:this.treeMate,multiple:this.multiple,size:this.menuSize,renderOption:this.renderOption,renderLabel:this.renderLabel,value:this.mergedValue,style:[this.menuProps?.style,this.cssVars],onToggle:this.handleToggle,onScroll:this.handleMenuScroll,onFocus:this.handleMenuFocus,onBlur:this.handleMenuBlur,onKeydown:this.handleMenuKeydown,onTabOut:this.handleMenuTabOut,onMousedown:this.handleMenuMousedown,show:this.mergedShow,showCheckmark:this.showCheckmark,resetMenuOnOptionsChange:this.resetMenuOnOptionsChange,scrollbarProps:this.scrollbarProps}),{_:1,empty:Fe(()=>[this.$slots.empty?.()]),header:Fe(()=>[this.$slots.header?.()]),action:Fe(()=>[this.$slots.action?.()])},16,["onResize","inlineThemeDisabled","virtualScroll","class","clsPrefix","labelField","valueField","nodeProps","theme","themeOverrides","treeMate","multiple","size","renderOption","renderLabel","value","style","onToggle","onScroll","onFocus","onBlur","onKeydown","onTabOut","onMousedown","show","showCheckmark","resetMenuOnOptionsChange","scrollbarProps"])),this.displayDirective==="show"?[[Xo,this.mergedShow],[Pt,this.handleMenuClickOutside,void 0,{capture:!0}]]:[[Pt,this.handleMenuClickOutside,void 0,{capture:!0}]])):null)},8,["appear","onAfterLeave"])))},8,["show","to","teleportDisabled","containerClass","width","placement"]))])})],2)}});export{yn as S,mt as T,Ln as a,sn as b,wn as c,an as t};
