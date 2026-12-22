/*
 * ACSL language grammar based on official specification 1.13.
 * Meant for use with ANTLR.
 * Copyright belongs to original authors.
 *
 * Built up by Maxim Menshchikov.
 *
 * This work is licensed under the Creative Commons Attribution 4.0
 * International License. To view a copy of this license,
 * visit http://creativecommons.org/licenses/by/4.0/ or send a letter
 * to Creative Commons, PO Box 1866, Mountain View, CA 94042, USA.
 */
grammar ACSL;

import C;

// Edit to get rid of dependency upon ANTLR C++ target.
@parser::preinclude {
    #include "CParser.h"
}

// own additions --- start
@lexer::members {
  var skipCommentSymbols bool;
  var inAcslLineComment bool;
}
// own additions --- end

id
    : Identifier
    ;
string
    : StringLiteral+
    ;

// term.tex
literal
    : '\\true'                                          # true_constant
    | '\\false'                                         # false_constant
    // let's use C classes
    | Constant                                          # trivial_constant
    | string                                            # string_constant
    ;

unary_op
    : '+' | '-'
    | '!'
    | '-'
    | '*'
    | '&'
    ;

// Alternatives of a left-recursive ANTLR rule are listed from the highest to
// the lowest precedence. Binary operators follow C/ACSL precedence:
// postfix > unary > multiplicative > additive > shift > & > ^ > | > --> > ?:.
// Relational and logical operators are deliberately not terms: they belong to
// `pred`, otherwise `a < b && c < d` would be ambiguous.
term
    : literal                                           # literal_term
    | poly_id                                           # variable_term
    | term '[' term ']'                                 # array_access_term
    | term '[' low=term? ':' high=term? ']'             # slice_term
    | '{' term '\\with' '[' term ']' '=' term '}'       # array_func_modifier_term
    | term '.' id                                       # structure_field_access_term
    | '{' term '\\with' '.' id '=' term '}'             # field_func_modifier_term
    | term '->' id                                      # pointer_structure_field_access_term
    | unary_op term                                     # unary_op_term
// before cast_term, so that `(n) - 1` is not read as the cast `(n)(-1)`
    | '(' term ')'                                      # parentheses_term
    | '(' pred ')' '?' term ':' term                    # pred_cond_term
    | '(' pred '?' term ':' term ')'                    # pred_cond_term
    | '(' type_expr ')' term                            # cast_term
    | term op=('*' | '/' | '%') term                    # binary_op_term
    | term op=('+' | '-') term                          # binary_op_term
    | term op=('<<' | '>>') term                        # binary_op_term
    | term op='&' term                                  # binary_op_term
    | term op='^' term                                  # binary_op_term
    | term op='|' term                                  # binary_op_term
    | term op=('-->' | '<-->') term                     # binary_op_term
    | poly_id '(' term (',' term)* ')'                  # func_application_term
    | <assoc=right> term '?' term ':' term              # ternary_cond_term
    | '\\let' id '=' term ';' term                      # local_binding_term
    | 'sizeof' '(' term ')'                             # sizeof_term
    | 'sizeof' '(' typeName ')'                         # sizeof_type_term
// No `id ':' term` naming here: it made `bound: 0 <= x` attach the label to
// the term `0`. Labels are predicate-level (syntactic_naming_pred).
// oldandresult.tex
    | '\\old' '(' term ')'                              # old_term
    | '\\result'                                        # result_term
// own additions: indexed result for multi-return functions
    | '\\result_' Constant                              # result_n_term
// memory.tex:
    | '\\null'                                          # null_term
    | '\\base_addr' one_label? '(' term ')'             # base_addr_term
    | '\\block_length' one_label? '(' term ')'          # block_length_term
// start of own addition
    | '\\length' one_label? '(' term ')'                # length_term
// end of own addition
    | '\\offset' one_label?  '(' term ')'               # offset_term
    | '{' '\\allocation' '}' one_label?   '(' term ')'  # allocation_term
// exitbehavior.tex
    | '\\exit_status'                                   # exit_status_term
// at.tex
    | '\\at' '(' term ',' label_id ')'                  # at_term
// own additions - start
    | '\\internal'                                      # internal_term
// own additions - end
    ;

poly_id
    : Identifier
    ;

// predicate.tex
rel_op
    : '==' | '!=' | '<=' | '>=' | '>' | '<'
    ;

// A separate rule keeps the entire predicate in the scope of \let.
let_pred
    : '\\let' id '=' pred ';' pred
    ;

// Same convention as `term`: alternatives are ordered from the highest to the
// lowest precedence (! > && > ^^ > || > ==> > <==> > ==/!= > ?: > binders/naming).
pred
    : '\\true'                          # logical_true_pred
    | '\\false'                         # logical_false_pred
    | let_pred                          # local_binding_pred
    | term (rel_op term)+               # comparison_pred
    | poly_id                           # variable_pred
    | ident '(' term (',' term)* ')'    # predicate_application_pred
    | '(' pred ')'                      # parentheses_pred
    | '!' pred                          # negation_pred
    | pred '&&' pred                    # conjunction_pred
    | pred '^^' pred                    # exclusive_or_pred
    | pred '||' pred                    # disjunction_pred
    | <assoc=right> pred '==>' pred     # implication_pred
    | pred '<==>' pred                  # equivalence_pred
    | pred op=('==' | '!=') pred        # predicate_comparison_pred
    | <assoc=right> pred '?' pred ':' pred # ternary_condition_pred
    | term '?' pred ':' pred            # ternary_condition_term_pred
    | '\\forall' binders ';' pred       # universal_quantification_pred
    | '\\exists' binders ';' pred       # existential_quantification_pred
    | id ':' pred                       # syntactic_naming_pred
    | string ':' pred                   # syntactic_naming_pred
// oldandresult.tex
    | '\\old' '(' pred ')'              # old_pred
// loc.tex
    | '\\subset' '(' tset ',' tset ')'  # set_inclusion_pred
    | term '\\in' tset                  # set_membership_pred
// memory.tex:
    | '\\allocable' one_label? '(' term ')'                         # allocable_pred
    | '\\freeable' one_label? '(' term ')'                          # freeable_pred
    | '\\fresh'   two_labels? '(' term ',' term ')'                 # fresh_pred
    | '\\valid'  one_label?  '(' location_address ')'               # valid_pred
    | '\\initialized'  one_label?  '(' location_address ')'         # initialized_pred
    | '\\valid_read'  one_label? '(' location_address ')'           # valid_read_pred
    | '\\separated' '(' location_address ',' location_addresses ')' # separated_pred
// own additions:
    | '\\tagged' '(' location ',' string ')'                        # tagged_pred
    | '\\context_tagged' '(' strings ')'                            # context_tagged_pred
    | '\\report' '(' pred ',' string ')'                            # report_pred
// a boolean-valued term used as a predicate, e.g. `requires flag;`
    | term                              # term_pred
// end of own additions
    ;

ident
    : id
    ;

// binders.tex
binders
    : binder (',' binder)*
    ;

// Both the Go-like `i, j integer` and the ACSL `integer i, j` orders are accepted.
binder
    : variable_ident (',' variable_ident)* type_expr
    | type_expr variable_ident (',' variable_ident)*
    ;

type_expr
    : logic_type_expr | typeName
    ;

logic_type_expr
    : built_in_logic_type | id
    ;

built_in_logic_type
    : 'boolean' | 'integer' | 'real'
    ;

variable_ident
    : id
    | '*' variable_ident
    | variable_ident '[]'
    | '(' variable_ident ')'
    ;

// logic specifications
clause_kind
    : 'check'
    | 'admit'
    ;

logic_def 
    : logic_predicate_def
    | logic_function_def
    | lemma_def
    ;

logic_predicate_def
    : 'predicate' poly_id parameters? '=' pred ';'
    ;

logic_function_def
    : 'logic' poly_id parameters type_expr '=' term ';'
    ;

lemma_def
    : clause_kind? 'lemma' poly_id ':' pred ';'
    ;

parameters
    : '(' parameter (',' parameter)* ')'
    ;

parameter
    : variable_ident (',' variable_ident)* type_expr
    | type_expr variable_ident (',' variable_ident)*
    ;

// fn_behavior.tex
//function_contract
//    : requires_clause* terminates_clause? decreases_clause? simple_clause* named_behavior* completeness_clause*
//    ;
function_contract
    : requires_clause+ terminates_clause? decreases_clause? simple_clause* named_behavior* completeness_clause*
    | requires_clause* terminates_clause decreases_clause? simple_clause* named_behavior* completeness_clause*
    | requires_clause* terminates_clause? decreases_clause simple_clause* named_behavior* completeness_clause*
    | requires_clause* terminates_clause? decreases_clause? simple_clause+ named_behavior* completeness_clause*
    | requires_clause* terminates_clause? decreases_clause? simple_clause* named_behavior+ completeness_clause*
    | requires_clause* terminates_clause? decreases_clause? simple_clause* named_behavior* completeness_clause+
    ;


requires_clause
    : 'requires' pred ';'
    ;

terminates_clause
    : 'terminates' pred ';'
    ;

decreases_clause
    : 'decreases' term ('for' id)? ';'
    ;

simple_clause
    : assigns_clause | ensures_clause
    | allocation_clause | abrupt_clause
    | locks_clause | unlocks_clause // author's additions
    | async_clause | joins_clause // author's additions
    | sleeps_clause | interleaves_clause // author's additions
    | threaded_clause | shares_clause // author's additions
    | tagged_clause | tags_clause // author's additions
    | forks_clause | executes_clause // author's additions
    | report_clause // author's additions
    ;

// Author's additions: 'report pre failure as' clause
report_pre_failure_clause
    : 'report' 'pre' 'failure' 'as' string ';'
    ;

// Author's additions: 'report post failure as' clause
report_post_failure_clause
    : 'report' 'post' 'failure' 'as' string ';'
    ;

// Author's additions: 'report match as' clause
report_match_clause
    : 'report' 'match' 'as' string ';'
    ;

// Author's additions: report * clause
report_clause
    : report_pre_failure_clause
    | report_post_failure_clause
    | report_match_clause
    ;

assigns_clause
    : 'assigns' locations ';'
    ;

// Author's additions: 'forks' clause
forks_clause
    : 'forks' ';'
    ;

// Author's additions: 'executes' clause
executes_clause
    : 'executes' term ';'
    ;

// Author's additions: 'locks' clause
locks_clause
    : 'locks' locations ';'
    ;

// Author's additions: 'unlocks' clause
unlocks_clause
    : 'unlocks' locations ';'
    ;

// Author's additions: 'async' clause
async_clause
    : 'async' location '->' location ';'
    ;

// Author's additions: 'joins' clause
joins_clause
    : 'joins' locations ';'
    ;

// Author's additions: 'sleeps' clause
sleeps_clause
    : 'sleeps' term ';'
    ;

// Author's additions: 'interleaves' clause
interleaves_clause
    : 'interleaves' 'with' locations ';'
    ;

// Author's additions: 'threaded' clause
threaded_clause
    : 'threaded' ';'
    ;

// Author's additions: 'shares' clause
shares_clause
    : 'shares' locations ';'
    ;

// Author's additions: 'tagged' clause
tagged_clause
    : 'tagged' strings ';'
    ;

// Author's additions: 'tags' clause
tags_clause
    : 'tags' string '->' location ';'
    ;

strings
    : string (',' string)*
    ;

locations
    : location (',' location)* | '\\nothing'
    ;

location
    : tset
    ;

ensures_clause
    : 'ensures' pred ';'
    ;

named_behavior
    : 'behavior' id ':' behavior_body
    ;

behavior_body
    : assumes_clause* requires_clause* simple_clause*
    ;

assumes_clause
    : 'assumes' pred ';'
    ;

completeness_clause
    : ('complete' | 'disjoint') 'behaviors' (id (',' id)*)? ';'
    ;

// loc.tex
tset
    : '\\empty'                         # tset_empty
    | tset '->' id                      # tset_pointer_access
    | tset '.' id                       # tset_member_access
    | '*' tset                          # tset_deref
    | '&' tset                          # tset_addr
    | tset '[' tset ']'                 # tset_array_access
    | term? '..' term?                  # tset_range
    | '\\union' ( tset (',' tset)* )    # tset_union
    | '\\inter' ( tset (',' tset)* )    # tset_intersection
    | tset '+' tset                     # tset_plus
    | '(' tset ')'                      # tset_paren
    | '{' tset '|' binders (':' pred)? '}'  # tset_binders
    | '{' (tset (',' tset)*)? '}'           # tset_set
    | term                                  # tset_term
    ;

c_compound_statement
    : '{' declaration* statement* assertion+ '}'
    ;

c_statement
    : assertion c_statement
    ;

// assertion
//     : '/*@' 'assert' pred ';' '*/'
//     | '/*@' 'for' id (',' id)* ':' 'assert' pred ';' '*/'
//     ;
assertion
    : AcslCommentStart Newline* 'assert' pred ';' acsl_comment_end
    | AcslCommentStart Newline* 'for' id (',' id)* ':' 'assert' pred ';' acsl_comment_end
    ;



// allocation.tex
allocation_clause
    : 'allocates' dyn_allocation_addresses ';' # allocates_clause
    | 'frees' dyn_allocation_addresses ';'     # frees_clause
    ;

loop_allocation
    : 'loop' 'allocates' dyn_allocation_addresses ';'
    | 'loop' 'frees'  dyn_allocation_addresses ';'
    ;

dyn_allocation_addresses
    : location_addresses
    | '\\nothing'
    ;

// memory.tex
one_label
    : '{' label_id '}'
    ;

two_labels
    : '{' label_id ',' label_id '}'
    ;

location_addresses
    : location_address (',' location_address)*
    ;

location_address
    : tset
    ;

// exitbehaviour.tex
abrupt_clause
    : exits_clause
    ;

exits_clause
    : 'exits' pred ';'
    ;

abrupt_clause_stmt
    : breaks_clause | continues_clause | returns_clause
    ;

breaks_clause
    : 'breaks' pred ';'
    ;

continues_clause
    : 'continues' pred ';'
    ;

returns_clause
    : 'returns' pred ';'
    ;

// at.tex
label_id
    : 'Here' | 'Old' | 'Pre' | 'Post'
    | 'LoopEntry' | 'LoopCurrent' | 'Init'
    | id
    ;

// loops.tex
//loop_annot
//    : loop_clause* loop_behavior* loop_variant?
//    ;
loop_annot
    : loop_clause+ loop_behavior* loop_variant?
    | loop_clause* loop_behavior+ loop_variant?
    | loop_clause* loop_behavior* loop_variant
    ;


loop_clause
    : loop_invariant | loop_assigns | loop_allocation
    ;

loop_invariant
    : 'loop' 'invariant' pred ';'
    ;

loop_assigns
    : 'loop' 'assigns' locations ';'
    ;

loop_behavior
    : 'for' id (',' id)* ':' loop_clause+
    ;

loop_variant
    : 'loop' 'variant' term ';'
    | 'loop' 'variant' term 'for' id ';'
    ;

// st_contracts.tex
//statement_contract
//    : ('for' id (',' id)* ':')? requires_clause* simple_clause_stmt* named_behavior_stmt* completeness_clause*
//    ;

statement_contract
    : ('for' id (',' id)* ':')? statement_contract_body
    ;

statement_contract_body
    : requires_clause+ simple_clause_stmt* named_behavior_stmt* completeness_clause*
    | requires_clause* simple_clause_stmt+ named_behavior_stmt* completeness_clause*
    | requires_clause* simple_clause_stmt* named_behavior_stmt+ completeness_clause*
    | requires_clause* simple_clause_stmt* named_behavior_stmt* completeness_clause+
    ;

simple_clause_stmt
    : simple_clause | abrupt_clause_stmt
    ;

named_behavior_stmt
    : 'behavior' id ':' behavior_body_stmt
    ;

behavior_body_stmt
    : assumes_clause* requires_clause* simple_clause_stmt*
    ;

// AcslCommentStart
//    : '/*' ( '@' | ('\r'? '\n') [ \t]* '@' ) {skipCommentSymbols = true;}
//    ;

AcslCommentStart
    : '/*' ( '@' | ('\r'? '\n') [ \t]* '@' ) {skipCommentSymbols = true;}
    | '//@' {inAcslLineComment = true;}
    ;


// AcslCommentEnd
//    : '*/' {skipCommentSymbols = false;}
//    ;

AcslCommentEnd
    : '*/' {skipCommentSymbols = false;}
    | {inAcslLineComment}? ('\r'? '\n' | '\r') {inAcslLineComment = false;}
    ;

AcslCommentIntermediate
    : '@' { if skipCommentSymbols {
				l.Skip()
			 }  }
    ;

acsl_comment_end
    : AcslCommentEnd
    | EOF
    ;

acsl_comment_logic_defs
    : AcslCommentStart Newline* logic_def+ AcslCommentEnd Newline*
    ;

acsl_comment_contract
    : AcslCommentStart Newline* function_contract AcslCommentEnd Newline*
    ;

acsl_comment_assertion
    : Newline* assertion Newline*
    ;

acsl_comment_loop_annot
    : AcslCommentStart Newline* loop_annot AcslCommentEnd Newline*
    ;

acsl_comment_statement_contract
    : AcslCommentStart Newline* statement_contract AcslCommentEnd Newline*
    ;

acsl_comment
    : acsl_comment_contract
    | acsl_body_comment
    ;

// Inside a Go function, a contract containing only requires/ensures
// describes a statement even though it also matches function_contract.
acsl_body_comment
    : acsl_comment_logic_defs
    | acsl_comment_assertion
    | acsl_comment_loop_annot
    | acsl_comment_statement_contract
    ;
// own additions --- end
