import { chamar, enviarVideo, ErroDaAPI } from "./chamadas.js";

const $ = (seletor) => document.querySelector(seletor);

const EXTENSOES = /\.(mp4|mov|avi|mkv|webm|wmv|flv)$/i;
const ENVIOS_SIMULTANEOS = 3;
const POR_PAGINA = 50;
const LIMITE_MAXIMO = 500;
const ESPERA_COM_VIDEO_EM_ANDAMENTO = 3000;
const ESPERA_SEM_NOVIDADE = 15000;

const NOMES_DOS_STATUS = {
  na_fila: "Na fila",
  processando: "Processando",
  concluido: "Concluído",
  erro: "Erro",
};

const formatoDeData = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short", timeStyle: "short" });
const formatoDeNumero = new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 1 });

let sessao = 0; // muda a cada abertura ou fechamento, para descartar respostas antigas
let aoPerderSessao = () => {};
let relogio;
let limite = POR_PAGINA;
let tamanhoMaximo = Infinity;
let enviosAtivos = 0;
const espera = [];
let itens = new Map(); // o que está na tela, por id do vídeo

export function abrirVideos(avisarSessaoPerdida) {
  sessao++;
  aoPerderSessao = avisarSessaoPerdida;
  limite = POR_PAGINA;
  atualizar().catch(console.error);
}

export function fecharVideos() {
  sessao++;
  clearTimeout(relogio);
  espera.length = 0;
  $("#envios").replaceChildren();
  $("#videos").replaceChildren();
  itens.clear();
}

async function atualizar() {
  clearTimeout(relogio);
  const atual = sessao;
  let proxima = ESPERA_SEM_NOVIDADE;
  try {
    const resposta = await chamar("GET", `/api/videos?limite=${limite}`);
    if (atual !== sessao) return;
    tamanhoMaximo = resposta.tamanho_maximo;
    $("#regras-envio").textContent = `mp4, mov, avi, mkv, webm, wmv ou flv, com até ${tamanhoLegivel(tamanhoMaximo)}`;
    mostrar(resposta.videos);
    if (resposta.videos.some(({ status }) => status === "na_fila" || status === "processando")) {
      proxima = ESPERA_COM_VIDEO_EM_ANDAMENTO;
    }
  } catch (erro) {
    if (!(erro instanceof ErroDaAPI)) throw erro;
    if (atual !== sessao) return;
    if (erro.codigo === "nao_autenticado") {
      aoPerderSessao();
      return;
    }
    $("#aviso-lista").textContent = `Não foi possível atualizar a lista. ${erro.message}`;
    $("#aviso-lista").hidden = false;
  }
  clearTimeout(relogio);
  relogio = setTimeout(atualizar, proxima);
}

function mostrar(videos) {
  $("#aviso-lista").hidden = true;
  $("#sem-videos").hidden = videos.length > 0;
  $("#mostrar-mais").hidden = videos.length < limite || limite >= LIMITE_MAXIMO;

  // Só troca o que mudou. Refazer a lista a cada consulta tiraria o foco e o clique de quem
  // está usando um dos links.
  const lista = $("#videos");
  const novos = new Map();
  for (const video of videos) {
    const conteudo = JSON.stringify(video);
    const atual = itens.get(video.id);
    novos.set(video.id, atual?.conteudo === conteudo ? atual : { conteudo, item: criarVideo(video) });
  }
  for (const [id, { item }] of itens) {
    if (novos.get(id)?.item !== item) item.remove();
  }
  [...novos.values()].forEach(({ item }, posicao) => {
    if (lista.children[posicao] !== item) lista.insertBefore(item, lista.children[posicao] ?? null);
  });
  itens = novos;
}

function criarVideo(video) {
  const { item, detalhe } = criarItem(video.nome_arquivo);
  detalhe.textContent = `${tamanhoLegivel(video.tamanho)}, enviado em ${formatoDeData.format(new Date(video.criado_em))}`;
  if (video.status === "concluido") {
    detalhe.textContent += `, ${video.imagens} ${video.imagens === 1 ? "imagem" : "imagens"}`;
    const baixar = criar("a", "", "Baixar .zip");
    baixar.href = `/api/videos/${video.id}/zip`;
    baixar.download = "";
    baixar.setAttribute("aria-label", `Baixar imagens de ${video.nome_arquivo}`);
    item.append(baixar);
  }
  if (video.motivo_erro) {
    const motivo = criar("div", "item-detalhe falha", video.motivo_erro);
    detalhe.after(motivo);
  }
  item.append(criar("span", `status status-${video.status}`, NOMES_DOS_STATUS[video.status] ?? video.status));
  return item;
}

function acrescentar(arquivos) {
  for (const arquivo of arquivos) {
    const envio = criarEnvio(arquivo);
    $("#envios").append(envio.item);
    if (!EXTENSOES.test(arquivo.name)) {
      envio.falhar("Este formato não é aceito.");
    } else if (arquivo.size === 0) {
      envio.falhar("O arquivo está vazio.");
    } else if (arquivo.size > tamanhoMaximo) {
      envio.falhar(`O vídeo passa do limite de ${tamanhoLegivel(tamanhoMaximo)}.`);
    } else {
      espera.push({ arquivo, envio });
    }
  }
  iniciarEnvios();
}

function iniciarEnvios() {
  while (enviosAtivos < ENVIOS_SIMULTANEOS && espera.length > 0) {
    enviosAtivos++;
    enviar(espera.shift()).finally(() => {
      enviosAtivos--;
      iniciarEnvios();
    }).catch(console.error);
  }
}

async function enviar({ arquivo, envio }) {
  const atual = sessao;
  try {
    await enviarVideo(arquivo, envio.progredir);
    envio.item.remove();
  } catch (erro) {
    if (atual !== sessao) return;
    if (erro.codigo === "nao_autenticado") {
      aoPerderSessao();
      return;
    }
    envio.falhar(erro.message);
  }
  if (atual === sessao) atualizar().catch(console.error);
}

function criarEnvio(arquivo) {
  const { item, detalhe } = criarItem(arquivo.name);
  detalhe.textContent = "Aguardando a vez";
  const barra = criar("progress");
  barra.max = 1;
  barra.value = 0;
  barra.setAttribute("aria-label", `Envio de ${arquivo.name}`);
  item.append(barra);
  return {
    item,
    progredir(parte) {
      barra.value = parte;
      detalhe.textContent = parte < 1 ? `Enviando, ${Math.floor(parte * 100)}%` : "Finalizando";
    },
    falhar(mensagem) {
      detalhe.textContent = mensagem;
      detalhe.classList.add("falha");
      const dispensar = criar("button", "link", "Dispensar");
      dispensar.type = "button";
      dispensar.addEventListener("click", () => item.remove());
      barra.replaceWith(dispensar);
    },
  };
}

function criarItem(nome) {
  const item = criar("li");
  const texto = criar("div", "item-texto");
  const titulo = criar("div", "item-nome", nome);
  titulo.title = nome;
  const detalhe = criar("div", "item-detalhe");
  texto.append(titulo, detalhe);
  item.append(texto);
  return { item, detalhe };
}

function criar(tag, classe = "", texto = "") {
  const elemento = document.createElement(tag);
  elemento.className = classe;
  elemento.textContent = texto;
  return elemento;
}

function tamanhoLegivel(bytes) {
  if (bytes >= 1024 ** 3) return `${formatoDeNumero.format(bytes / 1024 ** 3)} GB`;
  if (bytes >= 1024 ** 2) return `${formatoDeNumero.format(bytes / 1024 ** 2)} MB`;
  return `${formatoDeNumero.format(Math.max(bytes / 1024, 0.1))} KB`;
}

$("#escolher").addEventListener("click", () => $("#arquivos").click());
$("#arquivos").addEventListener("change", (evento) => {
  acrescentar(evento.target.files);
  evento.target.value = ""; // permite escolher o mesmo arquivo de novo
});
$("#mostrar-mais").addEventListener("click", () => {
  limite = Math.min(limite + POR_PAGINA, LIMITE_MAXIMO);
  atualizar().catch(console.error);
});

const area = $("#area-envio");
// Sem isto, soltar um arquivo fora da área faria o navegador sair da página.
for (const nome of ["dragover", "drop"]) window.addEventListener(nome, (evento) => evento.preventDefault());
area.addEventListener("dragover", () => area.classList.add("arrastando"));
area.addEventListener("dragleave", () => area.classList.remove("arrastando"));
area.addEventListener("drop", (evento) => {
  area.classList.remove("arrastando");
  acrescentar(evento.dataTransfer.files);
});
