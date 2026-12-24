ALTER TABLE videos
    ADD COLUMN chave_resultado text,
    ADD COLUMN imagens         integer CHECK (imagens > 0),
    ADD CONSTRAINT videos_resultado_so_concluido
        CHECK ((status = 'concluido') = (chave_resultado IS NOT NULL AND imagens IS NOT NULL));
