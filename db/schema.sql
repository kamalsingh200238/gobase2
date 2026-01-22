\restrict zeSdmkDFf1UrQ1xA4ZE4UdaSRoCFqgMb9Qp9WLi6sSSCCDmLUTtcz0IDNuDj3j6

-- Dumped from database version 17.6 (Debian 17.6-2.pgdg13+1)
-- Dumped by pg_dump version 17.7 (Homebrew)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: generate_uuid_v7(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.generate_uuid_v7() RETURNS uuid
    LANGUAGE plpgsql
    AS $$
DECLARE
    -- 48-bit timestamp in milliseconds
    unix_ts_ms     bigint;
    -- Clock sequence and random bits
    random_bytes   bytea;
    -- The final UUIDv7 value
    uuid_bytes     bytea;
BEGIN
    -- 1. Get the current time in milliseconds since the UNIX epoch
    -- clock_timestamp() is used for the highest possible precision within a transaction
    unix_ts_ms := (EXTRACT(EPOCH FROM clock_timestamp()) * 1000)::bigint;

    -- 2. Generate 10 random bytes (80 bits)
    -- We need 74 random bits in total for a UUIDv7
    random_bytes := gen_random_bytes(10);

    -- 3. Construct the 16-byte (128-bit) UUID
    uuid_bytes := B'';

    -- Bytes 0-5: 48-bit unix_ts_ms
    -- The timestamp is shifted right to extract the most significant bytes
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, (unix_ts_ms >> 40) & 255);
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, (unix_ts_ms >> 32) & 255);
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, (unix_ts_ms >> 24) & 255);
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, (unix_ts_ms >> 16) & 255);
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, (unix_ts_ms >> 8) & 255);
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, unix_ts_ms & 255);

    -- Byte 6: version and first 4 bits of rand_a
    -- Version is 7 (0111)
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, (B'0111' || (GET_BYTE(random_bytes, 0) & 15)::bit(4))::bit(8)::integer);

    -- Byte 7: last 8 bits of rand_a
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, GET_BYTE(random_bytes, 1));

    -- Byte 8: variant and first 6 bits of rand_b
    -- Variant is 2 (10xx)
    uuid_bytes := uuid_bytes || SET_BYTE(B'\0', 0, (B'10' || (GET_BYTE(random_bytes, 2) & 63)::bit(6))::bit(8)::integer);

    -- Bytes 9-15: remaining 56 bits of rand_b
    uuid_bytes := uuid_bytes || SUBSTRING(random_bytes FROM 4 FOR 7);

    -- 4. Convert the bytea to uuid type
    RETURN ENCODE(uuid_bytes, 'hex')::uuid;
END;
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: password_reset_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.password_reset_tokens (
    token_hash text NOT NULL,
    user_id uuid NOT NULL,
    expires_at timestamp with time zone NOT NULL
);


--
-- Name: remember_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.remember_tokens (
    id uuid DEFAULT public.generate_uuid_v7() NOT NULL,
    user_id uuid NOT NULL,
    token_hash text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_used_at timestamp with time zone
);


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    version character varying NOT NULL
);


--
-- Name: sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sessions (
    id text NOT NULL,
    user_id uuid NOT NULL,
    ip_address text,
    user_agent text,
    payload text NOT NULL,
    last_activity timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL
);


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id uuid DEFAULT public.generate_uuid_v7() NOT NULL,
    full_name text NOT NULL,
    email text NOT NULL,
    password_hash text NOT NULL,
    email_verified_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: password_reset_tokens password_reset_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.password_reset_tokens
    ADD CONSTRAINT password_reset_tokens_pkey PRIMARY KEY (token_hash);


--
-- Name: remember_tokens remember_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.remember_tokens
    ADD CONSTRAINT remember_tokens_pkey PRIMARY KEY (id);


--
-- Name: remember_tokens remember_tokens_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.remember_tokens
    ADD CONSTRAINT remember_tokens_token_hash_key UNIQUE (token_hash);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: sessions sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (id);


--
-- Name: users users_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: idx_remember_tokens_token_hash; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_remember_tokens_token_hash ON public.remember_tokens USING btree (token_hash);


--
-- Name: idx_remember_tokens_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_remember_tokens_user_id ON public.remember_tokens USING btree (user_id);


--
-- Name: idx_sessions_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_sessions_id ON public.sessions USING btree (id);


--
-- Name: idx_sessions_users; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_sessions_users ON public.sessions USING btree (user_id);


--
-- Name: idx_users_email; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_email ON public.users USING btree (email);


--
-- Name: idx_users_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_id ON public.users USING btree (id);


--
-- Name: password_reset_tokens password_reset_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.password_reset_tokens
    ADD CONSTRAINT password_reset_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: remember_tokens remember_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.remember_tokens
    ADD CONSTRAINT remember_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: sessions sessions_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

\unrestrict zeSdmkDFf1UrQ1xA4ZE4UdaSRoCFqgMb9Qp9WLi6sSSCCDmLUTtcz0IDNuDj3j6


--
-- Dbmate schema migrations
--

INSERT INTO public.schema_migrations (version) VALUES
    ('00000000000000'),
    ('00000000000001'),
    ('20260122231902');
