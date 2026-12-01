-- table: mail_lists（订阅列表）

-- @phase pre
CREATE SEQUENCE public.mail_lists_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_lists (
    id bigint NOT NULL,
    name character varying(150) NOT NULL,
    description text,
    double_opt_in boolean DEFAULT false NOT NULL,
    is_public boolean DEFAULT true NOT NULL,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp with time zone
);

ALTER SEQUENCE public.mail_lists_id_seq OWNED BY public.mail_lists.id;

ALTER TABLE ONLY public.mail_lists ALTER COLUMN id SET DEFAULT nextval('public.mail_lists_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.mail_lists
    ADD CONSTRAINT mail_lists_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_mail_lists_public ON public.mail_lists USING btree (is_public);

-- @phase data
INSERT INTO public.mail_lists (id, name, description, double_opt_in, is_public)
VALUES (1, 'default', '默认列表', false, false) ON CONFLICT DO NOTHING;

SELECT pg_catalog.setval('public.mail_lists_id_seq', 1, true);
