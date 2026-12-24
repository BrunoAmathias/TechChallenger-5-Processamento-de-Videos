const $ = (seletor) => document.querySelector(seletor);

const formularios = { entrar: $("#form-entrar"), cadastrar: $("#form-cadastrar") };
const titulos = { entrar: "Entrar", cadastrar: "Criar conta" };

class ErroDaAPI extends Error {
  constructor({ codigo, mensagem, campos = {} }) {
    super(mensagem);
    this.codigo = codigo;
    this.campos = campos;
  }
}

async function chamar(metodo, caminho, dados) {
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

  const corpo = await resposta.json().catch(() => null);
  throw new ErroDaAPI(corpo?.erro ?? {
    codigo: "indisponivel",
    mensagem: "O serviço está indisponível. Tente de novo em instantes.",
  });
}

function avisar(mensagem) {
  $("#aviso").textContent = mensagem;
  $("#aviso").hidden = !mensagem;
}

function mostrarErrosDosCampos(formulario, campos) {
  for (const elemento of formulario.querySelectorAll("[data-campo]")) {
    const nome = elemento.dataset.campo;
    elemento.textContent = campos[nome] ?? "";
    formulario.elements[nome].setAttribute("aria-invalid", String(nome in campos));
  }
  formulario.querySelector('[aria-invalid="true"]')?.focus();
}

function mostrarAcesso(modo) {
  $("#tela-videos").hidden = true;
  $("#sessao").hidden = true;
  $("#tela-acesso").hidden = false;
  $("#titulo-acesso").textContent = titulos[modo];
  for (const [nome, formulario] of Object.entries(formularios)) formulario.hidden = nome !== modo;
  avisar("");
  formularios[modo].querySelector("input").focus();
}

function mostrarVideos(usuario) {
  $("#tela-acesso").hidden = true;
  $("#nome-usuario").textContent = usuario.nome;
  $("#sessao").hidden = false;
  $("#tela-videos").hidden = false;
}

async function entrar({ email, senha }) {
  const { usuario } = await chamar("POST", "/api/acesso/entrar", { email, senha });
  mostrarVideos(usuario);
}

async function cadastrar(dados) {
  await chamar("POST", "/api/acesso/usuarios", dados);
  await entrar(dados);
}

function aoEnviar(formulario, acao) {
  const botao = formulario.querySelector('[type="submit"]');
  formulario.addEventListener("submit", async (evento) => {
    evento.preventDefault();
    avisar("");
    mostrarErrosDosCampos(formulario, {});
    botao.disabled = true;
    try {
      await acao(Object.fromEntries(new FormData(formulario)));
      formulario.reset();
    } catch (erro) {
      if (!(erro instanceof ErroDaAPI)) throw erro;
      if (Object.keys(erro.campos).length === 0) avisar(erro.message);
      mostrarErrosDosCampos(formulario, erro.campos);
    } finally {
      botao.disabled = false;
    }
  });
}

aoEnviar(formularios.entrar, entrar);
aoEnviar(formularios.cadastrar, cadastrar);

for (const botao of document.querySelectorAll("[data-ir-para]")) {
  botao.addEventListener("click", () => mostrarAcesso(botao.dataset.irPara));
}

$("#sair").addEventListener("click", async () => {
  await chamar("POST", "/api/acesso/sair").catch(() => null);
  mostrarAcesso("entrar");
});

try {
  mostrarVideos(await chamar("GET", "/api/acesso/eu"));
} catch (erro) {
  mostrarAcesso("entrar");
  if (erro.codigo !== "nao_autenticado") avisar(erro.message);
}
