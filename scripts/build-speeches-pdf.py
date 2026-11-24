"""Gera o PDF de falas a partir de docs/FALAS-APRESENTACAO.md (ReportLab/Arial)."""
import re
from collections import Counter
from pathlib import Path
from xml.sax.saxutils import escape

from reportlab.lib import colors
from reportlab.lib.pagesizes import A4
from reportlab.lib.styles import ParagraphStyle
from reportlab.lib.units import mm
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.platypus import KeepTogether, PageBreak, Paragraph, SimpleDocTemplate, Spacer

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "docs/FALAS-APRESENTACAO.md"
OUTPUT = ROOT / "output/pdf/StreamHub_Falas_Equipe.pdf"
pdfmetrics.registerFont(TTFont("Body", "C:/Windows/Fonts/arial.ttf"))
pdfmetrics.registerFont(TTFont("Bold", "C:/Windows/Fonts/arialbd.ttf"))
NAVY = colors.HexColor("#17394D")
TEAL = colors.HexColor("#007D78")
BODY = ParagraphStyle("body", fontName="Body", fontSize=10.5, leading=14.7, spaceAfter=8, textColor=NAVY)
NOTE = ParagraphStyle("note", parent=BODY, fontSize=8.6, leading=12, textColor=colors.HexColor("#536B7C"),
    backColor=colors.HexColor("#EDF4F6"), borderPadding=7, spaceBefore=4, spaceAfter=12)
TITLE = ParagraphStyle("title", fontName="Bold", fontSize=25, leading=30, spaceAfter=16, textColor=NAVY)
SECTION = ParagraphStyle("section", fontName="Bold", fontSize=17, leading=22, spaceAfter=14, textColor=TEAL)
SLIDE = ParagraphStyle("slide", fontName="Bold", fontSize=12, leading=16, spaceAfter=9, textColor=NAVY)


def paragraph(text, style=BODY):
    return Paragraph(escape(text.replace("—", "-").replace("–", "-")).replace("\n", "<br/>"), style)


speaker = None
slides = []
current = None

for chunk in SOURCE.read_text(encoding="utf-8").split("\n\n"):
    chunk = " ".join(chunk.splitlines()).strip()

    if chunk in ("# Lucas", "# Jhonathan", "# Vitor", "# Rafael"):
        speaker = chunk[2:]
    elif match := re.match(r"## Slide (\d+) [—–-] (.+)", chunk):
        current = {"number": int(match[1]), "title": match[2], "speaker": speaker, "paragraphs": []}

        slides.append(current)
    elif current is not None and not chunk.startswith("#"):
        current["paragraphs"].append(chunk)

assert sorted(slide["number"] for slide in slides) == list(range(1, 40))
groups = [
    ("Lucas", "Abertura, arquitetura e interface", [s for s in slides if s["number"] <= 10]),
    ("Lucas", "Retorno para o encerramento", [s for s in slides if s["number"] >= 36]),
    ("Jhonathan", "Saga, cota e compensação", [s for s in slides if s["speaker"] == "Jhonathan"]),
    ("Vitor", "Contratos e mensageria confiável", [s for s in slides if s["speaker"] == "Vitor"]),
    ("Rafael", "Scanner, nuvem, recuperação e escala", [s for s in slides if s["speaker"] == "Rafael"]),
]
story = [paragraph("StreamHub", TITLE), paragraph("Falas da equipe\nRoteiro de ensaio dos 39 slides", SECTION)]
story += [paragraph("Sistemas Distribuídos - FURB | Revisão de 24/11/2026"), Spacer(1, 10 * mm)]
story += [paragraph("Um único PDF, organizado por integrante", SECTION)]

for name, detail, members in groups:
    numbers = [s["number"] for s in members]
    story.append(paragraph(f"{name}: slides {min(numbers)} a {max(numbers)}. {detail}."))

story += [Spacer(1, 9 * mm), paragraph("Ordem em palco", SECTION),
    paragraph("Lucas (1-10) > Jhonathan (11-18) > Vitor (19-27) > Rafael (28-35) > Lucas (36-39)."),
    paragraph("As páginas do Lucas estão reunidas para facilitar o ensaio. O encerramento só acontece depois do bloco do Rafael."),
    paragraph("Como usar", SECTION),
    paragraph("O texto principal é a fala sugerida. As caixas de apoio indicam comandos, cuidados e passagens entre integrantes; não precisam ser lidas ao público."),
    paragraph("Ensaiem os oito cenários antes da defesa. Ao vivo, executem o escolhido pelo professor e reservem tempo para o caminho feliz. Não afirmem resultados de falhas sem conferir as evidências."),
    paragraph("Base: docs/apresentacao.md, TOPICOS-APRESENTACAO.md e revisão de código de 24/11/2026. Conteúdo editável: docs/FALAS-APRESENTACAO.md.", NOTE)]

for name, detail, members in groups:
    offset = 0

    while offset < len(members):
        remaining = len(members) - offset
        size = 2 if remaining in (2, 4) else min(3, remaining)
        story.append(PageBreak())
        story.append(paragraph(f"{name} | {detail}", SECTION))

        for slide in members[offset:offset + size]:
            content = [paragraph(f"Slide {slide['number']} - {slide['title']}", SLIDE)]

            for text in slide["paragraphs"]:
                is_note = text.startswith(">")
                content.append(paragraph(text.lstrip("> ") if is_note else text, NOTE if is_note else BODY))

            content.append(Spacer(1, 5 * mm))
            story.append(KeepTogether(content))

        offset += size


def footer(canvas, document):
    canvas.saveState()
    canvas.setStrokeColor(TEAL)
    canvas.line(18 * mm, 281 * mm, 192 * mm, 281 * mm)
    canvas.setFont("Bold", 8)
    canvas.setFillColor(NAVY)
    canvas.drawString(18 * mm, 284 * mm, "STREAMHUB / FALAS DA EQUIPE")
    canvas.setFont("Body", 8)
    canvas.drawString(18 * mm, 11 * mm, "Ensaio da apresentação | 24/11/2026 | FURB")
    canvas.drawRightString(192 * mm, 11 * mm, str(document.page))
    canvas.restoreState()


OUTPUT.parent.mkdir(parents=True, exist_ok=True)
document = SimpleDocTemplate(str(OUTPUT), pagesize=A4, leftMargin=18 * mm, rightMargin=18 * mm,
    topMargin=24 * mm, bottomMargin=19 * mm, title="StreamHub - Falas da equipe", author="Equipe StreamHub")
document.build(story, onFirstPage=footer, onLaterPages=footer)
print(OUTPUT)
counts = Counter()

for slide in slides:
    counts[slide["speaker"]] += sum(len(p.split()) for p in slide["paragraphs"] if not p.startswith(">"))

print("Palavras de fala por integrante:", dict(counts))
