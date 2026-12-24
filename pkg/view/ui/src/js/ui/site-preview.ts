/* 编译器输出的预览事实是唯一来源；状态不进入业务请求或作者文档。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    var mode = global.document.querySelector<HTMLMetaElement>('meta[name="site-preview-mode"]');
    var active = !!mode && mode.content === 'readonly';
    var marker = global.document.querySelector<HTMLMetaElement>('meta[name="site-preview-state"]');
    var states = ['default','loading','empty','unauthenticated','validation-error','service-error','submitting','success','out-of-stock','variant-required','forbidden','not-found'];
    var state = active && marker && states.indexOf(marker.content) !== -1 ? marker.content : 'default';
    global.WPSitePreview = Object.freeze({active:active, state:state, states:Object.freeze(states)});
})(window as WBUIGlobalHost);
