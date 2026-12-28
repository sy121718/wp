-- table: gift_cards
-- @phase ddl
CREATE TABLE public.gift_cards (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    user_id bigint NOT NULL CHECK(user_id>0),
    name varchar(60) NOT NULL,
    currency varchar(3) NOT NULL,
    balance bigint NOT NULL CHECK(balance>=0),
    funded bigint NOT NULL CHECK(funded>=balance),
    frozen boolean NOT NULL DEFAULT false,
    expires_at timestamptz NOT NULL,
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL,
    UNIQUE(project_id,site_id,id)
);
ALTER TABLE public.gift_cards ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.gift_cards FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.gift_cards
    USING (project_id=NULLIF(current_setting('app.project_id',true),'')::uuid)
    WITH CHECK (project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX gift_cards_holder ON public.gift_cards(project_id,site_id,user_id,expires_at);
CREATE INDEX gift_cards_recent ON public.gift_cards(project_id,site_id,create_time DESC,id);
-- @phase fk
ALTER TABLE public.gift_cards ADD FOREIGN KEY(site_id,project_id) REFERENCES public.sites(id,project_id);
ALTER TABLE public.gift_cards ADD FOREIGN KEY(user_id) REFERENCES public.users(id);
