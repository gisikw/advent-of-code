# make -s -f solution.mk INPUT=<input file> PART=<1|2>

empty :=
space := $(empty) $(empty)
tab := $(empty)	$(empty)
define newline


endef

# $(file <) reads the whole input (dropping the final newline). To count lines,
# squeeze out blanks, turn each newline into a marker word, and count markers.
text := $(file < $(INPUT))
squeezed := $(subst $(space),,$(subst $(tab),,$(text)))
breaks := $(filter __NL__,$(subst $(newline), __NL__ ,$(squeezed)))
lines := $(if $(text),$(words x $(breaks)),0)

$(info Received $(lines) lines of input for part $(PART))

all: ; @:
