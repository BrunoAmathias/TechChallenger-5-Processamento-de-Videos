export class ErroDaAPI extends Error {
  constructor({ codigo, mensagem, campos = {} }) {
    super(mensagem);
    this.codigo = codigo;
    this.campos = campos;
  }
}

export async function chamar(metodo, caminho, dados) {
  let resposta;
  try {
    resposta = await fetch(caminho, {
      method: metodo,
      headers: dados ? { "Content-Type": "application/json" } : {},
      body: dados ? JSON.stringify(dados) : undefined,
    });
  } catch {
    throw new ErroDaAPI({ codigo: "sem_conexao", mensagem: "Sem conexão com o servidor. Tente de novo." });
  }
  if (resposta.ok) return resposta.status === 204 ? null : resposta.json();

  throw erroDaResposta(resposta.status, await resposta.text().catch(() => ""));
}

function erroDaResposta(situacao, texto) {
  try {
    return new ErroDaAPI(JSON.parse(texto).erro);
  } catch {
    // O próprio gateway responde sem JSON quando recusa ou não alcança o serviço.
    return new ErroDaAPI(situacao === 429
      ? { codigo: "muitas_chamadas", mensagem: "Muitas chamadas seguidas. Aguarde um instante e tente de novo." }
      : { codigo: "indisponivel", mensagem: "O serviço está indisponível. Tente de novo em instantes." });
  }
}

// Usa XMLHttpRequest porque o fetch não informa o progresso do envio.
export function enviarVideo(arquivo, aoProgredir) {
  return new Promise((resolver, rejeitar) => {
    const formulario = new FormData();
    formulario.append("video", arquivo);
    const pedido = new XMLHttpRequest();
    pedido.open("POST", "/api/videos");
    pedido.upload.addEventListener("progress", (evento) => {
      if (evento.lengthComputable) aoProgredir(evento.loaded / evento.total);
    });
    pedido.addEventListener("load", () => {
      if (pedido.status === 202) resolver(JSON.parse(pedido.responseText));
      else rejeitar(erroDaResposta(pedido.status, pedido.responseText));
    });
    pedido.addEventListener("error", () => rejeitar(new ErroDaAPI({
      codigo: "sem_conexao", mensagem: "O envio foi interrompido. Tente de novo.",
    })));
    pedido.send(formulario);
  });
}
