# Roadmap

## Escopo

### Adicionar DNS por domínio

Quando diferentes servidores do AD possuem diferentes DNS, consultas por hostname utilizando o padrão da maquina não encontram maquinas em outro domínio.

### Importar arvore do Active Directory

Adicionar hosts individualmente demora muito tempo mesmo com ferramentas de importação txt/csv.

### Autenticar hostname das maquinas

Em ambientes que utilizam DHCP, a consulta DNS por hostname pode retornar um IP que está atualmente sendo utilizado por outro host.

### Lista de domínios configuráveis

Permitir adicionar maquinas caso haja mais de 2 domínios diferentes na rede.

### Permitir adicionar credenciais individuais

Hosts que não tem domínio configurado (Workgroup) possuem credenciais individuais.
