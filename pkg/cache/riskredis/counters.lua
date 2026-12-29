-- 同一动作、工程与站点的本次操作键在一个槽内。摘要及随机凭据都不含业务原文。
local source, network, account, receipts = KEYS[1], KEYS[2], KEYS[3], KEYS[4]
local op, token, profile, actor, ip, user = unpack(ARGV)
local windows, reputation, correlation = ARGV[7]=='1', ARGV[8]=='1', ARGV[9]=='1'
local rep = windows and 10 or 5
local daily = rep+2
local function get(key, field)
    return tonumber(redis.call('HGET',key,field) or '0')
end
local function track(key, value)
    if redis.call('HLEN',key) < 8 then
        redis.call('HSET',key,value,1)
    end
end
-- 下面仅用作去重和计数，不在 Lua 中复制风控判定。请求重试不会重复增加次数。
local seen = redis.call('HGET',receipts,token)
if op ~= 'attempt' then
    if seen ~= 'A' or redis.call('EXISTS',source) == 0 then return {0} end
    redis.call('HSET',receipts,token,'F')
    if reputation then
        redis.call('HINCRBY',KEYS[rep],op,1)
        redis.call('EXPIRE',KEYS[rep],1800)
    end
    -- 每日每个范围最多 32768 个匿名画像，每个画像两个字段。
    -- 只有新画像会增加字段数。满载仍执行原有的分钟和短期计数。
    local stored=1
    if ARGV[11] then
        local key, id = KEYS[daily], ARGV[11]
        local ok, fail = 'g'..id, 'b'..id
        if redis.call('HEXISTS',key,ok)==1 or redis.call('HLEN',key)<65536 then
            redis.call('HSETNX',key,ok,0)
            redis.call('HSETNX',key,fail,0)
            redis.call('HINCRBY',key,op=='success' and ok or fail,1)
            redis.call('EXPIRE',key,tonumber(ARGV[10]))
        else
            stored=-1
        end
    end
    if op == 'success' then return {stored} end
    if windows then
        redis.call('INCR',KEYS[5])
        redis.call('EXPIRE',KEYS[5],300)
    end
    redis.call('HINCRBY',source,'fail',1)
    if actor ~= '' and redis.call('HEXISTS',source,'a'..actor) == 1 then
        redis.call('HINCRBY',source,'f'..actor,1)
    end
    if user ~= '' then
        redis.call('HINCRBY',account,'fail',1)
        if redis.call('HLEN',account) < 9 then redis.call('HSET',account,ip,1) end
        redis.call('EXPIRE',account,90)
    end
    return {stored}
end
if not seen then
    if redis.call('HLEN',receipts) >= 32768 then return redis.error_reply('risk capacity exceeded') end
    redis.call('HSET',receipts,token,'A')
    redis.call('EXPIRE',receipts,90)
    redis.call('HINCRBY',source,'total',1)
    if actor ~= '' then
        -- 与内存实现一样，按插入顺序轮转最近 8 个主体。
        if redis.call('HEXISTS',source,'a'..actor) == 0 then
            local slot = 'slot'..(get(source,'actors') % 8)
            local previous = redis.call('HGET',source,slot)
            if previous then redis.call('HDEL',source,'a'..previous,'f'..previous) end
            redis.call('HSET',source,slot,actor)
            redis.call('HINCRBY',source,'actors',1)
        end
        redis.call('HINCRBY',source,'a'..actor,1)
    end
    redis.call('EXPIRE',source,90)
    track(network,profile)
    redis.call('EXPIRE',network,90)
end
local prev = {0,0,0,0}
if windows then
    for i=1,4 do prev[i] = tonumber(redis.call('GET',KEYS[i+5]) or '0') end
end
local good,bad,failed = 0,0,0
if reputation then
    good = get(KEYS[rep],'success') + get(KEYS[rep+1],'success')
    bad = get(KEYS[rep],'failure') + get(KEYS[rep+1],'failure')
end
if correlation then
    for slot=0,math.min(8,get(source,'actors'))-1 do
        local subject = redis.call('HGET',source,'slot'..slot)
        if subject and get(source,'f'..subject)>0 then failed=failed+1 end
    end
end
local result = {get(source,'total'),get(source,'fail'),math.min(8,get(source,'actors')),
        get(source,'a'..actor),get(source,'f'..actor),redis.call('HLEN',network),
        get(account,'fail'),math.max(0,redis.call('HLEN',account)-1),
        prev[1],prev[2],prev[3],prev[4],good,bad,failed}

-- 一次脚本内合并读取，不在 Redis 中重复实现评分算法。
for i=11,#ARGV do
    local pair=redis.call('HMGET',KEYS[daily+i-11],'g'..ARGV[i],'b'..ARGV[i])
    result[#result+1]=tonumber(pair[1] or '0')
    result[#result+1]=tonumber(pair[2] or '0')
end
return result
