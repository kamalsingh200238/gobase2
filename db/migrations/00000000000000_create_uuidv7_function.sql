-- migrate:up
CREATE OR REPLACE FUNCTION generate_uuid_v7()
RETURNS uuid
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

-- migrate:down
DROP FUNCTION IF EXISTS generate_uuid_v7();
