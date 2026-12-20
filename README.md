# gogenzod

`gogenzod` génère des schémas [Zod 4](https://zod.dev) en TypeScript à partir des `struct` d'un package Go.
L'analyse est statique (`go/packages` et `go/types`) : le code analysé n'est jamais exécuté.

## Utilisation

```sh
go build -o bin/gogenzod .
./bin/gogenzod --ts 6 --output ./ts/types ./api
```

Un package est désigné par un dossier (`./api`, `./api/...` avec ses sous-packages) ou par un chemin
d'import Go. Plusieurs packages peuvent être donnés.

| Option | Rôle | Défaut |
|---|---|---|
| `-c`, `--config` | fichier de configuration | `gogenzod.yaml`, s'il existe |
| `-o`, `--output` | dossier des fichiers générés | obligatoire (option ou fichier) |
| `--ts` | version de TypeScript visée (seule la 6 est acceptée) | `6` |
| `-x`, `--exclude` | types à ne pas générer | aucun |
| `--no-validate` | ignorer les tags `validate` | désactivé |

## Fichier de configuration

Les réglages peuvent être écrits dans `gogenzod.yaml`. La commande `gogenzod`, sans argument, le lit
alors dans le dossier courant ; `--config` désigne un autre fichier.

```yaml
# gogenzod.yaml
packages:
  - ./api/...
output: ./ts/types
ts: 6
exclude:
  - History
  - "*DTO"
no-validate: false
```

- Les chemins relatifs du fichier partent de **son** dossier, ceux de la ligne de commande du dossier courant.
- La ligne de commande a priorité : des packages en argument ou une option remplacent la valeur du
  fichier. `--exclude` remplace toute la liste, et `--no-validate=false` annule `no-validate: true`.
- Une clé inconnue est une erreur, pour qu'une faute de frappe ne passe pas inaperçue.
- En YAML, un motif qui commence par `*` doit être entre guillemets.

## Exclure des types

```sh
gogenzod --output ./ts/types --exclude "History,com.Status,*DTO" ./api
```

Les noms sont séparés par des virgules, et l'option peut être répétée. Un type se désigne par son nom
(`History`), précédé au besoin de son package (`com.History`) ou de son chemin d'import
(`example.com/com.History`). Les jokers `*` et `?` sont acceptés.

- Aucun schéma n'est généré pour un type exclu, ni pour les types qu'il est seul à référencer.
- Un champ de ce type est conservé, avec `z.unknown()`.
- Les champs d'une struct embarquée exclue restent dans la struct qui l'embarque : ils font partie de
  son JSON.
- Exclure un type générique (`Page`) exclut toutes ses instanciations.
- Un nom qui ne correspond à aucun type est signalé par un avertissement.

## Ce qui est généré

- Les `struct` exportées des packages demandés, et tous les types qu'elles référencent, y compris ceux
  d'autres packages et d'autres modules.
- Un fichier `.ts` par package Go, plus un `index.ts` (`export * as <package>`).
- Pour chaque type : le schéma, le type TypeScript et une fonction qui valide une donnée.

```ts
export const UserSchema = z.object({
  id: z.int(),
});
export type User = z.infer<typeof UserSchema>;
export function parseUser(data: unknown): User {
  return UserSchema.parse(data);
}
```

`parseUser` lève une `ZodError` si la donnée n'est pas valide.

Les fichiers existants du dossier de sortie ne sont pas supprimés : après le renommage d'un package,
l'ancien fichier est à effacer à la main.

## Correspondance des types

Les schémas décrivent le JSON produit par `encoding/json` (tags `json`, `omitempty`, `omitzero`,
`string`, structs embarquées).

| Go | Zod 4 |
|---|---|
| `string`, `bool`, `float*` | `z.string()`, `z.boolean()`, `z.number()` |
| `int*`, `uint*` | `z.int()`, `z.int().nonnegative()` |
| pointeur | `.nullable()` |
| `omitempty`, `omitzero` | `.optional()` |
| slice, tableau | `z.array()`, `.length(n)` pour un tableau |
| `[]byte` | `z.base64()` |
| map | `z.record()`, `z.partialRecord()` si la clé est un enum |
| type avec constantes exportées | `z.enum()` (chaînes) ou `z.literal()` (nombres) |
| `time.Time`, `time.Duration` | `z.iso.datetime({ offset: true })`, `z.int()` |
| UUID (google, gofrs), `decimal.Decimal` | `z.guid()`, `z.string()` |
| `MarshalText` | `z.string()` |
| `MarshalJSON` | le type passé à `json.Marshal`, sinon `z.unknown()` |
| `any`, interface, `json.RawMessage` | `z.unknown()` |
| type générique `Page[User]` | schéma `PageUserSchema` |

Les commentaires Go des types et des champs deviennent des commentaires JSDoc.

## `MarshalJSON` personnalisé

La forme du JSON est lue dans le code de la méthode : c'est le type de la valeur passée à `json.Marshal`
(struct temporaire, type `alias`, champ, etc.).

```go
func (h History) MarshalJSON() ([]byte, error) {
	tmp := struct {
		Epoch int64 `json:"epoch"`
	}{Epoch: h.At.Unix()}
	return json.Marshal(tmp) // Le schéma contient "epoch".
}
```

La déduction échoue, avec un avertissement, si la méthode construit le JSON autrement ou si ses
`return` encodent des types différents.

Avec un receveur pointeur (`func (h *History) MarshalJSON`), `encoding/json` n'appelle pas la méthode
pour une valeur non adressable (`json.Marshal(h)`, valeur d'une map). Le schéma suppose qu'elle est
appelée, et un avertissement le rappelle. Un receveur valeur évite ce piège.

## Tags `validate`

Les tags de [go-playground/validator](https://github.com/go-playground/validator) deviennent des
contraintes Zod.

| Règle | Zod |
|---|---|
| `required` | champ obligatoire et non nul ; `""`, `0` et `false` refusés (sauf pour un pointeur) |
| `omitempty`, `omitzero`, `omitnil` | la valeur vide est acceptée sans les autres contraintes |
| `min`, `max`, `len`, `gt`, `gte`, `lt`, `lte`, `eq`, `ne` | longueur, taille ou valeur (`time.Duration` : `1s`, `5m`) |
| `oneof` | `z.enum()`, `z.literal()` |
| `email`, `url`, `http_url`, `uuid`, `uuid4`, `ulid`, `jwt`, `base64`, `base64url` | format Zod |
| `ip`, `ipv4`, `ipv6`, `cidr`, `cidrv4`, `cidrv6`, `datetime` (RFC 3339 ou `2006-01-02`) | format Zod |
| `alpha`, `alphanum`, `numeric`, `number`, `hexadecimal`, `hexcolor`, `ascii`, `printascii`, `e164` | expression régulière de `validator` |
| `startswith`, `endswith`, `contains`, `excludes`, `lowercase`, `uppercase`, `unique` | contrainte équivalente |
| `dive`, `keys`, `endkeys` | contraintes sur les éléments et les clés |
| `a\|b` | `z.union()`, pour des formats de chaîne |

L'option `--no-validate` ignore ces tags : les schémas décrivent alors seulement le JSON produit par Go.
Elle convient aux réponses d'API, qui peuvent contenir des valeurs que la validation refuse (`""` ou `0`
sur un champ `required`). Les types enum restent limités à leurs constantes.

Les autres règles (comparaisons entre champs comme `eqfield`, `required_if`, règles personnalisées, etc.)
sont ignorées avec un avertissement.

Écarts connus avec `validator` :

- une adresse e-mail accentuée (`é@exemple.fr`) est acceptée par `validator`, refusée par Zod ;
- `z.url()` accepte quelques URL mal formées (`http:/a`) que `validator` refuse ;
- `min` et `max` comptent en JavaScript des unités UTF-16 : un emoji vaut 2, contre 1 en Go ;
- un type enum refuse toute valeur hors de ses constantes, même sans règle `oneof`.

## Limites connues

- **Valeur zéro des enums** : un champ non renseigné vaut `""` ou `0` en Go. S'il n'existe pas de
  constante pour cette valeur, le schéma la refuse.
- **Grands entiers** : `z.int()` refuse les valeurs au-delà de 2^53, que JavaScript ne représente pas
  exactement.
- **Drapeaux binaires** : une combinaison de constantes (`FlagA | FlagB`) est refusée.
- **Imports** : ils sont écrits sans extension (`./common`), ce qui convient à un bundler
  (`"moduleResolution": "bundler"`), mais pas à Node en ESM (`nodenext`).

## Développement

```sh
go test ./...
golangci-lint run ./...
```

Le module d'essai est dans `testdata/fixture`, la sortie attendue dans `testdata/golden`. Après un
changement volontaire de la sortie :

```sh
go test ./internal/generator -update
```
