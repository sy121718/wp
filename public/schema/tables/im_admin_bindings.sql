-- table: im_admin_bindings（管理员与 IM 账号绑定关系表）

-- @phase pre
CREATE SEQUENCE public.im_admin_bindings_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.im_admin_bindings (
    id bigint NOT NULL,
    bot_id uuid NOT NULL,
    external_user_id character varying(200) NOT NULL,
    external_name character varying(120) DEFAULT ''::character varying NOT NULL,
    admin_user_id bigint NOT NULL,
    allow_write boolean DEFAULT true NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER SEQUENCE public.im_admin_bindings_id_seq OWNED BY public.im_admin_bindings.id;

ALTER TABLE ONLY public.im_admin_bindings ALTER COLUMN id SET DEFAULT nextval('public.im_admin_bindings_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.im_admin_bindings
    ADD CONSTRAINT im_admin_bindings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.im_admin_bindings
    ADD CONSTRAINT uk_im_admin_bindings_bot_ext UNIQUE (bot_id, external_user_id);

-- @phase idx
CREATE INDEX idx_im_admin_bindings_admin ON public.im_admin_bindings USING btree (admin_user_id);

-- @phase fk
ALTER TABLE ONLY public.im_admin_bindings
    ADD CONSTRAINT im_admin_bindings_bot_id_fkey FOREIGN KEY (bot_id) REFERENCES public.im_bots(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.im_admin_bindings IS '管理员账号与 IM 外部账号绑定关系（用于 IM 控制后台与权限继承）';
