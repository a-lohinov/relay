#!/bin/zsh -f
# Opens a folder as a project in @APP@. Installed by @APP@.

usage="Usage: @NAME@ [folder]

Opens the folder as a project in @APP@: the current one unless you name another.

In a pane of @APP@, programs can also use panes beside theirs:
  @NAME@ run | wait | read | send | close | skill

To open a folder of such a name, write ./run."

case ${1-} in
-h | --help) print -r -- $usage; exit ;;
--) shift ;;
run | wait | read | send | close | skill)
	if [[ -z ${RELAY_PANE-} || ! -x ${RELAY_BIN-} ]]; then
		print -ru2 -- "@NAME@: “@NAME@ $1” works in a pane of @APP@"
		exit 1
	fi
	RELAY_NAME=@NAME@ exec "$RELAY_BIN" @FLAG@ "$@" ;;
-*) print -ru2 -- $usage; exit 2 ;;
esac
if (( $# > 1 )); then print -ru2 -- $usage; exit 2; fi

folder=${1:-.}
if [[ ! -e $folder ]]; then
	print -ru2 -- "@NAME@: there is no folder at $folder"
	exit 1
fi
folder=${folder:a}
[[ -d $folder ]] || folder=${folder:h}

LC_ALL=C
encoded=
for (( i = 1; i <= ${#folder}; i++ )); do
	c=$folder[i]
	if [[ $c == [-/._~A-Za-z0-9] ]]; then
		encoded+=$c
	else
		printf -v hex '%%%02X' "'$c"
		encoded+=$hex
	fi
done
exec /usr/bin/open "@NAME@://open?path=$encoded"
