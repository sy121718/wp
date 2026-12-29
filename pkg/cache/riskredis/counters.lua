-- 同一动作、站点与分钟的全部键在一个槽内。摘要及随机凭据都不含业务原文。
local source, network, account, receipts = KEYS[1], KEYS[2], KEYS[3], KEYS[4]
local op, token, profile, actor, ip, user = unpack(ARGV)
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
if op == 'failure' then
    if seen ~= 'A' or redis.call('EXISTS',source) == 0 then return {0} end
    redis.call('HSET',receipts,token,'F')
    redis.call('HINCRBY',source,'fail',1)
    if actor ~= '' and redis.call('HEXISTS',source,'a'..actor) == 1 then
        redis.call('HINCRBY',source,'f'..actor,1)
    end
    if user ~= '' then
        redis.call('HINCRBY',account,'fail',1)
        if redis.call('HLEN',account) < 9 then redis.call('HSET',account,ip,1) end
        redis.call('EXPIRE',account,90)
    end
    return {1}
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
return {get(source,'total'),get(source,'fail'),math.min(8,get(source,'actors')),
        get(source,'a'..actor),get(source,'f'..actor),redis.call('HLEN',network),
        get(account,'fail'),math.max(0,redis.call('HLEN',account)-1)}
