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
      var lastY=Math.max(0,window.scrollY||window.pageYOffset||0);
      var anchorY=lastY;
      var dir=0;
      var raf=0;
      var sync=function(){
        raf=0;
        if(window.getComputedStyle&&window.getComputedStyle(el).display==='none'){
          el.classList.remove('is-scroll-hidden');
          return;
        }
        var y=Math.max(0,window.scrollY||window.pageYOffset||0);
        var vh=window.innerHeight||0;
        var docH=(document.documentElement&&document.documentElement.scrollHeight)||0;
        var maxY=Math.max(0,docH-vh);
        var dy=y-lastY;
        lastY=y;
        if(y<=24){
          el.classList.remove('is-scroll-hidden');
          anchorY=y;
          dir=0;
          return;
        }
        if(dy>0&&dir<=0){dir=1;anchorY=y;}
        else if(dy<0&&dir>=0){dir=-1;anchorY=y;}
        if(dir>0&&y>56&&y-anchorY>18){
          el.classList.add('is-scroll-hidden');
          anchorY=y;
        }else if(dir<0&&y<maxY-12&&anchorY-y>18){
          el.classList.remove('is-scroll-hidden');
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
document.addEventListener('htmx:after:swap',initMobileToolbarAll);
document.addEventListener('wb:content-ready',initMobileToolbarAll);
})();
