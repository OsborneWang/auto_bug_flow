import{R as J,cd as Q,a8 as f,bn as g,L as I,O as s,N as $,ce as U,K as X,d as B,U as W,o as n,i as b,Q as Y,X as Z,Y as q,Z as ee,J as H,m as oe,c as z,I as C,aG as re,H as k,$ as ne,b as R,a_ as te,ab as A,bo as le,a2 as a,aS as se,cf as ie,cg as ae,ch as ce,ci as de}from"./index-B6UOFOIN.js";function ue(e){const{lineHeight:l,borderRadius:c,fontWeightStrong:m,baseColor:r,dividerColor:_,actionColor:P,textColor1:u,textColor2:d,closeColorHover:h,closeColorPressed:v,closeIconColor:p,closeIconColorHover:x,closeIconColorPressed:t,infoColor:o,successColor:y,warningColor:S,errorColor:w,fontSize:T}=e;return{...Q,fontSize:T,lineHeight:l,titleFontWeight:m,borderRadius:c,border:`1px solid ${_}`,color:P,titleTextColor:u,iconColor:d,contentTextColor:d,closeBorderRadius:c,closeColorHover:h,closeColorPressed:v,closeIconColor:p,closeIconColorHover:x,closeIconColorPressed:t,borderInfo:`1px solid ${f(r,g(o,{alpha:.25}))}`,colorInfo:f(r,g(o,{alpha:.08})),titleTextColorInfo:u,iconColorInfo:o,contentTextColorInfo:d,closeColorHoverInfo:h,closeColorPressedInfo:v,closeIconColorInfo:p,closeIconColorHoverInfo:x,closeIconColorPressedInfo:t,borderSuccess:`1px solid ${f(r,g(y,{alpha:.25}))}`,colorSuccess:f(r,g(y,{alpha:.08})),titleTextColorSuccess:u,iconColorSuccess:y,contentTextColorSuccess:d,closeColorHoverSuccess:h,closeColorPressedSuccess:v,closeIconColorSuccess:p,closeIconColorHoverSuccess:x,closeIconColorPressedSuccess:t,borderWarning:`1px solid ${f(r,g(S,{alpha:.33}))}`,colorWarning:f(r,g(S,{alpha:.08})),titleTextColorWarning:u,iconColorWarning:S,contentTextColorWarning:d,closeColorHoverWarning:h,closeColorPressedWarning:v,closeIconColorWarning:p,closeIconColorHoverWarning:x,closeIconColorPressedWarning:t,borderError:`1px solid ${f(r,g(w,{alpha:.25}))}`,colorError:f(r,g(w,{alpha:.08})),titleTextColorError:u,iconColorError:w,contentTextColorError:d,closeColorHoverError:h,closeColorPressedError:v,closeIconColorError:p,closeIconColorHoverError:x,closeIconColorPressedError:t}}const he={common:J,self:ue};var fe=I("alert",`
 line-height: var(--n-line-height);
 border-radius: var(--n-border-radius);
 position: relative;
 transition: background-color .3s var(--n-bezier);
 background-color: var(--n-color);
 text-align: start;
 word-break: break-word;
`,[s("border",`
 border-radius: inherit;
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 transition: border-color .3s var(--n-bezier);
 border: var(--n-border);
 pointer-events: none;
 `),$("closable",[I("alert-body",[s("title",`
 padding-right: 24px;
 `)])]),s("icon",{color:"var(--n-icon-color)"}),I("alert-body",{padding:"var(--n-padding)"},[s("title",{color:"var(--n-title-text-color)"}),s("content",{color:"var(--n-content-text-color)"})]),U({originalTransition:"transform .3s var(--n-bezier)",enterToProps:{transform:"scale(1)"},leaveToProps:{transform:"scale(0.9)"}}),s("icon",`
 position: absolute;
 left: 0;
 top: 0;
 align-items: center;
 justify-content: center;
 display: flex;
 width: var(--n-icon-size);
 height: var(--n-icon-size);
 font-size: var(--n-icon-size);
 margin: var(--n-icon-margin);
 `),s("close",`
 transition:
 color .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 position: absolute;
 right: 0;
 top: 0;
 margin: var(--n-close-margin);
 `),$("show-icon",[I("alert-body",{paddingLeft:"calc(var(--n-icon-margin-left) + var(--n-icon-size) + var(--n-icon-margin-right))"})]),$("right-adjust",[I("alert-body",{paddingRight:"calc(var(--n-close-size) + var(--n-padding) + 2px)"})]),I("alert-body",`
 border-radius: var(--n-border-radius);
 transition: border-color .3s var(--n-bezier);
 `,[s("title",`
 transition: color .3s var(--n-bezier);
 font-size: 16px;
 line-height: 19px;
 font-weight: var(--n-title-font-weight);
 `,[X("& +",[s("content",{marginTop:"9px"})])]),s("content",{transition:"color .3s var(--n-bezier)",fontSize:"var(--n-font-size)"})]),s("icon",{transition:"color .3s var(--n-bezier)"})]);const ge={...W.props,title:String,showIcon:{type:Boolean,default:!0},type:{type:String,default:"default"},bordered:{type:Boolean,default:!0},closable:Boolean,onClose:Function,onAfterLeave:Function,onAfterHide:Function};var be=B({name:"Alert",inheritAttrs:!1,props:ge,slots:Object,setup(e){const{mergedClsPrefixRef:l,mergedBorderedRef:c,inlineThemeDisabled:m,mergedRtlRef:r}=Z(e),_=W("Alert","-alert",fe,he,e,l),P=q("Alert",r,l),u=H(()=>{const{common:{cubicBezierEaseInOut:t},self:o}=_.value,{fontSize:y,borderRadius:S,titleFontWeight:w,lineHeight:T,iconSize:L,iconMargin:E,iconMarginRtl:M,closeIconSize:j,closeBorderRadius:F,closeSize:O,closeMargin:V,closeMarginRtl:N,padding:K}=o,{type:i}=e,{left:D,right:G}=le(E);return{"--n-bezier":t,"--n-color":o[a("color",i)],"--n-close-icon-size":j,"--n-close-border-radius":F,"--n-close-color-hover":o[a("closeColorHover",i)],"--n-close-color-pressed":o[a("closeColorPressed",i)],"--n-close-icon-color":o[a("closeIconColor",i)],"--n-close-icon-color-hover":o[a("closeIconColorHover",i)],"--n-close-icon-color-pressed":o[a("closeIconColorPressed",i)],"--n-icon-color":o[a("iconColor",i)],"--n-border":o[a("border",i)],"--n-title-text-color":o[a("titleTextColor",i)],"--n-content-text-color":o[a("contentTextColor",i)],"--n-line-height":T,"--n-border-radius":S,"--n-font-size":y,"--n-title-font-weight":w,"--n-icon-size":L,"--n-icon-margin":E,"--n-icon-margin-rtl":M,"--n-close-size":O,"--n-close-margin":V,"--n-close-margin-rtl":N,"--n-padding":K,"--n-icon-margin-left":D,"--n-icon-margin-right":G}}),d=m?ee("alert",H(()=>e.type[0]),u,e):void 0,h=oe(!0),v=()=>{const{onAfterLeave:t,onAfterHide:o}=e;t&&t(),o&&o()};return{rtlEnabled:P,mergedClsPrefix:l,mergedBordered:c,visible:h,handleCloseClick:()=>{Promise.resolve(e.onClose?.()).then(t=>{t!==!1&&(h.value=!1)})},handleAfterLeave:()=>{v()},mergedTheme:_,cssVars:m?void 0:u,themeClass:d?.themeClass,onRender:d?.onRender}},render(){return this.onRender?.(),n(),b(Y,{onAfterLeave:this.handleAfterLeave},{default:()=>{const{mergedClsPrefix:e,$slots:l}=this,c={class:[`${e}-alert`,this.themeClass,this.closable&&`${e}-alert--closable`,this.showIcon&&`${e}-alert--show-icon`,!this.title&&this.closable&&`${e}-alert--right-adjust`,this.rtlEnabled&&`${e}-alert--rtl`],style:this.cssVars,role:"alert"};return this.visible?(n(),z("div",A({key:1},A(this.$attrs,c)),[C(()=>this.closable&&(n(),b(re,{clsPrefix:e,class:k(`${e}-alert__close`),onClick:this.handleCloseClick},null,8,["clsPrefix","class","onClick"]))),C(()=>this.bordered&&(n(),z("div",{class:k(`${e}-alert__border`)},null,2))),C(()=>this.showIcon&&(n(),z("div",{class:k(`${e}-alert__icon`),"aria-hidden":"true"},[C(()=>ne(l.icon,()=>[(n(),b(se,{clsPrefix:e},{default:()=>{switch(this.type){case"success":return n(),b(de,{key:3});case"info":return n(),b(ce,{key:4});case"warning":return n(),b(ae,{key:5});case"error":return n(),b(ie,{key:6});default:return null}}},1032,["clsPrefix"]))]))],2))),R("div",{class:k([`${e}-alert-body`,this.mergedBordered&&`${e}-alert-body--bordered`])},[C(()=>te(l.header,m=>{const r=m||this.title;return r?(n(),z("div",{key:2,class:k(`${e}-alert-body__title`)},[C(()=>r)],2)):null})),C(()=>l.default&&(n(),z("div",{class:k(`${e}-alert-body__content`)},[C(()=>l.default())],2)))],2)],16)):null}},1032,["onAfterLeave"])}});const Ce={xmlns:"http://www.w3.org/2000/svg","xmlns:xlink":"http://www.w3.org/1999/xlink",viewBox:"0 0 512 512"},me=B({name:"ShieldCheckmarkOutline",render:function(l,c){return n(),z("svg",Ce,c[0]||(c[0]=[R("path",{fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32",d:"M336 176L225.2 304L176 255.8"},null,-1),R("path",{d:"M463.1 112.37C373.68 96.33 336.71 84.45 256 48c-80.71 36.45-117.68 48.33-207.1 64.37C32.7 369.13 240.58 457.79 256 464c15.42-6.21 223.3-94.87 207.1-351.63z",fill:"none",stroke:"currentColor","stroke-linecap":"round","stroke-linejoin":"round","stroke-width":"32"},null,-1)]))}});export{be as A,me as S};
