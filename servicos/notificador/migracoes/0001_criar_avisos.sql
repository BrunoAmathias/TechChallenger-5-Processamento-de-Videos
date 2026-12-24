-- Um registro por vídeo já avisado. O e-mail do usuário não é guardado aqui.
CREATE TABLE avisos (
    video_id   uuid        PRIMARY KEY,
    enviado_em timestamptz NOT NULL DEFAULT now()
);
