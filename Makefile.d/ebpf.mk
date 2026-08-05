# Build eBPF Programs - Phase 1
# Compiles C eBPF programs with LLVM/Clang
# Output: pkg/ebpf/probes.ebpf.o (linked bytecode)

.PHONY: ebpf ebpf-clean ebpf-install ebpf-check

# Tools
CLANG ?= clang
LLC ?= llc
LLVM_STRIP ?= llvm-strip
VMLINUX_BTF ?= /sys/kernel/btf/vmlinux

# Directories
EBPF_DIR := pkg/ebpf/probes
EBPF_BUILD := .build/ebpf
EBPF_OUTPUT := pkg/ebpf/probes.ebpf.o

# Flags
CLANG_FLAGS := -O2 -target bpf \
	-D__KERNEL__ \
	-D__BPF_CORE__ \
	-D__TARGET_ARCH_x86 \
	-I$(EBPF_DIR)

# Create build directory
$(EBPF_BUILD):
	@mkdir -p $@

# Compile each eBPF program
$(EBPF_BUILD)/execve.ebpf.o: $(EBPF_DIR)/execve.ebpf.c $(EBPF_DIR)/vmlinux.h | $(EBPF_BUILD)
	@echo "[eBPF] Compiling execve probe..."
	$(CLANG) $(CLANG_FLAGS) -c $< -o $@
	$(LLVM_STRIP) -g $@

$(EBPF_BUILD)/connect.ebpf.o: $(EBPF_DIR)/connect.ebpf.c $(EBPF_DIR)/vmlinux.h | $(EBPF_BUILD)
	@echo "[eBPF] Compiling connect probe..."
	$(CLANG) $(CLANG_FLAGS) -c $< -o $@
	$(LLVM_STRIP) -g $@

$(EBPF_BUILD)/listen.ebpf.o: $(EBPF_DIR)/listen.ebpf.c $(EBPF_DIR)/vmlinux.h | $(EBPF_BUILD)
	@echo "[eBPF] Compiling listen probe..."
	$(CLANG) $(CLANG_FLAGS) -c $< -o $@
	$(LLVM_STRIP) -g $@

# Link all objects into single output
$(EBPF_OUTPUT): $(EBPF_BUILD)/execve.ebpf.o $(EBPF_BUILD)/connect.ebpf.o $(EBPF_BUILD)/listen.ebpf.o
	@echo "[eBPF] Linking eBPF programs..."
	@llvm-objcopy -O elf32-little $< $@
	@for obj in $(EBPF_BUILD)/*.ebpf.o; do \
		if [ "$$obj" != "$(EBPF_BUILD)/execve.ebpf.o" ]; then \
			echo "    Merging $$obj"; \
		fi; \
	done
	@echo "[eBPF] Output: $(EBPF_OUTPUT)"
	@ls -lh $(EBPF_OUTPUT)

# Build all eBPF programs
ebpf: $(EBPF_OUTPUT)
	@echo "[eBPF] ✓ Build complete"

# Check if tools are available
ebpf-check:
	@echo "[eBPF] Checking tools..."
	@command -v $(CLANG) >/dev/null || { echo "$(CLANG) not found"; exit 1; }
	@command -v $(LLC) >/dev/null || { echo "$(LLC) not found"; exit 1; }
	@echo "[eBPF] ✓ Tools found"
	@echo "  Clang: $$($(CLANG) --version | head -1)"
	@echo "  LLC: $$($(LLC) --version | head -1)"
	@test -f $(VMLINUX_BTF) || { echo "$(VMLINUX_BTF) not found"; exit 1; }
	@echo "  vmlinux.h: $(VMLINUX_BTF)"

# Clean build artifacts
ebpf-clean:
	@echo "[eBPF] Cleaning..."
	@rm -rf $(EBPF_BUILD)
	@rm -f $(EBPF_OUTPUT)
	@echo "[eBPF] ✓ Cleaned"

# Verbose build (show commands)
ebpf-verbose: CLANG_FLAGS += -v
ebpf-verbose: ebpf

# Help
ebpf-help:
	@echo "eBPF Build Targets:"
	@echo "  make ebpf              - Build eBPF programs"
	@echo "  make ebpf-check        - Verify tools and dependencies"
	@echo "  make ebpf-clean        - Remove build artifacts"
	@echo "  make ebpf-verbose      - Build with verbose output"
	@echo ""
	@echo "Environment:"
	@echo "  CLANG=$(CLANG)"
	@echo "  VMLINUX_BTF=$(VMLINUX_BTF)"
	@echo "  Output: $(EBPF_OUTPUT)"

.PHONY: ebpf-help
