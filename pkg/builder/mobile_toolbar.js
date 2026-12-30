(function(){'use strict';
function initSkyThemeToggle(){
  if(typeof document==='undefined'||typeof window==='undefined')return;
  var root=document.documentElement;
  if(!root||root.dataset.skyThemeToggleBound==='1')return;
  root.dataset.skyThemeToggleBound='1';
  var current=function(){return root.getAttribute('data-theme')==='dark'?'dark':'light';};
  var sync=function(){var theme=current();document.querySelectorAll('[data-sky-theme-toggle]').forEach(function(btn){btn.setAttribute('aria-pressed',theme==='dark'?'true':'false');});};
  var apply=function(theme){root.setAttribute('data-theme',theme);try{window.localStorage.setItem('theme',theme);}catch(e){}sync();};
  document.addEventListener('click',function(e){var target=e.target instanceof Element?e.target.closest('[data-sky-theme-toggle]'):null;if(!target)return;e.preventDefault();apply(current()==='dark'?'light':'dark');});
  sync();
}

function initMobileToolbarAutoHide(){
  if(typeof document==='undefined'||typeof window==='undefined')return;
  var bars=document.querySelectorAll('nav.sky-mobile-bar[data-mb-autohide="1"]');
  for(var i=0;i<bars.length;i++){
    var bar=bars[i];
    if(bar.dataset.skyMbBound==='1')continue;
    bar.dataset.skyMbBound='1';
    (function(el){
      var position=function(){
        var maxY=Math.max(0,document.documentElement.scrollHeight-window.innerHeight);
        return Math.min(maxY,Math.max(0,window.scrollY));
      };
      var anchorY=position();
      var raf=0;
      var sync=function(){
        raf=0;
        var y=position();
        if(y===0||window.getComputedStyle(el).display==='none'){
          el.classList.remove('is-scroll-hidden');
          anchorY=y;
          return;
        }
        // 从最近的低点或高点累计，单帧长滚动也计入切换距离。
        var hidden=el.classList.contains('is-scroll-hidden');
        anchorY=hidden?Math.max(anchorY,y):Math.min(anchorY,y);
        if(hidden?anchorY-y>=8:y-anchorY>=32){
          el.classList.toggle('is-scroll-hidden',!hidden);
          anchorY=y;
        }
      };
      var onScroll=function(){
        if(!raf)raf=window.requestAnimationFrame(sync);
      };
      window.addEventListener('scroll',onScroll,{passive:true});
    })(bar);
  }
}
function initMobileToolbarAll(){initMobileToolbarAutoHide();initSkyThemeToggle();}
if(document.readyState==='loading'){document.addEventListener('DOMContentLoaded',initMobileToolbarAll,{once:true});}
else{initMobileToolbarAll();}
document.addEventListener('wb:content-ready',initMobileToolbarAll);
})();
