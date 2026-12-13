(function(){'use strict';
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
if(document.readyState==='loading'){document.addEventListener('DOMContentLoaded',initMobileToolbarAutoHide,{once:true});}
else{initMobileToolbarAutoHide();}
document.addEventListener('htmx:after:swap',initMobileToolbarAutoHide);
document.addEventListener('wb:content-ready',initMobileToolbarAutoHide);
})();
